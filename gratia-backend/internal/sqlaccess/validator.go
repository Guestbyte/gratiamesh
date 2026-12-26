package sqlaccess

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gratia/internal/datasources"

	"github.com/xwb1989/sqlparser"
)

// ValidationError carries a sanitized error_code safe to return to the LLM.
type ValidationError struct {
	Code    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func valErr(code, msg string) error {
	return &ValidationError{Code: code, Message: msg}
}

// RLSProvider builds a parameterized Postgres WHERE predicate for a relation
// starting at placeholder index startArg ($startArg). If blocked is true (e.g.
// a view backed by an RLS-protected base table), validation fails closed.
type RLSProvider func(rel string, startArg int) (predicate string, args []any, blocked bool)

// ValidateOptions configures ValidateRelational for Mode A or Mode B.
type ValidateOptions struct {
	AllowedSchemas   []string
	AllowedRelations map[string]bool
	TableColumns     map[string][]string
	PIICols          map[string]map[string]string
	RLSProvider      RLSProvider
	MaxRows          int
}

// OutputPII describes one output column position that must be masked post-query.
type OutputPII struct {
	Position int
	Column   string
	Handling string
}

// ValidatedQuery is the rewritten, Postgres-ready query plus security metadata.
type ValidatedQuery struct {
	SQL           string
	Args          []any
	Relations     []string
	OutputPII     []OutputPII
	RLSApplied    []string
	EffectiveRows int
}

// allowedFunctions is a strict whitelist of read-only scalar & aggregate SQL functions.
var allowedFunctions = map[string]bool{
	"count": true, "sum": true, "avg": true, "min": true, "max": true,
	"coalesce": true, "nullif": true, "greatest": true, "least": true,
	"lower": true, "upper": true, "trim": true, "btrim": true, "ltrim": true, "rtrim": true,
	"length": true, "char_length": true, "character_length": true,
	"substring": true, "substr": true, "left": true, "right": true,
	"concat": true, "concat_ws": true, "replace": true, "split_part": true, "position": true,
	"abs": true, "round": true, "ceil": true, "ceiling": true, "floor": true, "mod": true, "power": true, "sqrt": true,
	"date_trunc": true, "date_part": true, "extract": true, "now": true,
	"current_date": true, "current_timestamp": true, "to_char": true, "age": true,
	"bool_and": true, "bool_or": true, "array_agg": true, "string_agg": true,
	"cast": true,
}

func ValidateRelational(rawSQL string, opts ValidateOptions) (*ValidatedQuery, error) {
	trimmed := strings.TrimSpace(rawSQL)
	if trimmed == "" {
		return nil, valErr(ErrCodeParseError, "empty SQL query")
	}
	trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, ";"))
	if trimmed == "" {
		return nil, valErr(ErrCodeParseError, "empty SQL query")
	}
	if strings.Contains(trimmed, "--") || strings.Contains(trimmed, "/*") || strings.Contains(trimmed, "*/") {
		return nil, valErr(ErrCodeParseError, "SQL comments are not allowed")
	}
	if strings.Contains(trimmed, ";") {
		return nil, valErr(ErrCodeNotReadOnly, "only a single SQL statement is allowed")
	}
	if strings.Contains(trimmed, "$") {
		return nil, valErr(ErrCodeParseError, "dollar-quoted strings and parameters are not allowed")
	}

	stmt, err := sqlparser.Parse(trimmed)
	if err != nil {
		return nil, valErr(ErrCodeParseError, "unsupported or invalid SQL syntax (only standard SELECT/UNION without CTE/ILIKE/::cast is supported)")
	}

	switch stmt.(type) {
	case *sqlparser.Select, *sqlparser.Union:
	default:
		return nil, valErr(ErrCodeNotReadOnly, "only SELECT queries are allowed")
	}

	allowedSchemas := map[string]bool{}
	for _, s := range opts.AllowedSchemas {
		ns := strings.ToLower(strings.TrimSpace(s))
		if ns != "" && !datasources.IsForbiddenSystemSchema(ns) {
			allowedSchemas[ns] = true
		}
	}
	if len(allowedSchemas) == 0 && len(opts.AllowedRelations) == 0 {
		return nil, valErr(ErrCodeSchemaNotAllowed, "no schemas or tables are allowed")
	}

	v := &relValidator{
		opts:           opts,
		allowedSchemas: allowedSchemas,
		relations:      map[string]bool{},
		rlsApplied:     map[string]bool{},
		rlsRewrites:    map[*sqlparser.AliasedTableExpr]rlsRewrite{},
		nextArg:        1,
	}

	if err := v.walkAllowedNodes(stmt); err != nil {
		return nil, err
	}

	outPII, err := v.analyzeStmt(stmt)
	if err != nil {
		return nil, err
	}

	maxRows := opts.MaxRows
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}
	effectiveRows := maxRows
	if userLim, ok := extractTopLevelLimit(stmt); ok && userLim >= 0 && userLim < effectiveRows {
		effectiveRows = userLim
	}

	innerSQL := v.renderStmt(stmt)
	wrappedSQL := fmt.Sprintf("SELECT * FROM (%s) AS _q LIMIT %d", innerSQL, effectiveRows+1)

	rels := make([]string, 0, len(v.relations))
	for r := range v.relations {
		rels = append(rels, r)
	}
	sort.Strings(rels)

	rlsRels := make([]string, 0, len(v.rlsApplied))
	for r := range v.rlsApplied {
		rlsRels = append(rlsRels, r)
	}
	sort.Strings(rlsRels)

	return &ValidatedQuery{
		SQL:           wrappedSQL,
		Args:          v.rlsArgs,
		Relations:     rels,
		OutputPII:     outPII,
		RLSApplied:    rlsRels,
		EffectiveRows: effectiveRows,
	}, nil
}

type rlsRewrite struct {
	schema    string
	relation  string
	alias     string
	predicate string
}

type relValidator struct {
	opts           ValidateOptions
	allowedSchemas map[string]bool
	relations      map[string]bool
	rlsApplied     map[string]bool
	rlsRewrites    map[*sqlparser.AliasedTableExpr]rlsRewrite
	rlsArgs        []any
	nextArg        int
}

func (v *relValidator) walkAllowedNodes(root sqlparser.SQLNode) error {
	var walkErr error
	_ = sqlparser.Walk(func(node sqlparser.SQLNode) (bool, error) {
		if walkErr != nil {
			return false, nil
		}
		if node == nil {
			return true, nil
		}
		switch n := node.(type) {
		case *sqlparser.Select:
			if strings.TrimSpace(n.Lock) != "" {
				walkErr = valErr(ErrCodeNotReadOnly, "locking clauses (FOR UPDATE / LOCK IN SHARE MODE) are not allowed")
				return false, nil
			}
			if len(n.Comments) > 0 {
				walkErr = valErr(ErrCodeParseError, "SQL comments are not allowed")
				return false, nil
			}
		case *sqlparser.Union:
			if strings.TrimSpace(n.Lock) != "" {
				walkErr = valErr(ErrCodeNotReadOnly, "locking clauses are not allowed")
				return false, nil
			}
		case *sqlparser.FuncExpr:
			if n.Qualifier.String() != "" {
				walkErr = valErr(ErrCodeNotReadOnly, "qualified function calls are not allowed")
				return false, nil
			}
			fn := strings.ToLower(n.Name.String())
			if !allowedFunctions[fn] {
				walkErr = valErr(ErrCodeNotReadOnly, fmt.Sprintf("function %q is not allowed", fn))
				return false, nil
			}
		case *sqlparser.IndexHints:
			if n != nil {
				walkErr = valErr(ErrCodeParseError, "index hints are not allowed")
				return false, nil
			}
		case *sqlparser.AliasedTableExpr:
			if n.Hints != nil {
				walkErr = valErr(ErrCodeParseError, "index hints are not allowed")
				return false, nil
			}
			switch n.Expr.(type) {
			case sqlparser.TableName, *sqlparser.Subquery:
			default:
				walkErr = valErr(ErrCodeNotReadOnly, "only tables and subqueries are allowed in FROM")
				return false, nil
			}
		case sqlparser.SelectExprs, *sqlparser.StarExpr, *sqlparser.AliasedExpr,
			sqlparser.TableExprs, *sqlparser.JoinTableExpr, sqlparser.JoinCondition,
			*sqlparser.ParenTableExpr, sqlparser.TableName, *sqlparser.Subquery,
			sqlparser.TableIdent, sqlparser.ColIdent,
			*sqlparser.Where, *sqlparser.AndExpr, *sqlparser.OrExpr, *sqlparser.NotExpr,
			*sqlparser.ParenExpr, *sqlparser.ComparisonExpr, *sqlparser.RangeCond,
			*sqlparser.IsExpr, *sqlparser.ExistsExpr,
			*sqlparser.ColName, *sqlparser.SQLVal, *sqlparser.NullVal, sqlparser.BoolVal,
			sqlparser.ValTuple, *sqlparser.BinaryExpr, *sqlparser.UnaryExpr,
			*sqlparser.CaseExpr, *sqlparser.When,
			*sqlparser.ConvertExpr, *sqlparser.ConvertType,
			sqlparser.GroupBy, sqlparser.OrderBy, *sqlparser.Order, *sqlparser.Limit,
			*sqlparser.IntervalExpr, sqlparser.Exprs, sqlparser.Columns,
			sqlparser.Comments:
		default:
			walkErr = valErr(ErrCodeParseError, fmt.Sprintf("unsupported SQL construct (%T)", node))
			return false, nil
		}
		return true, nil
	}, root)
	return walkErr
}

func (v *relValidator) analyzeStmt(stmt sqlparser.Statement) ([]OutputPII, error) {
	switch s := stmt.(type) {
	case *sqlparser.Select:
		return v.analyzeSelect(s)
	case *sqlparser.Union:
		leftPII, err := v.analyzeStmt(s.Left)
		if err != nil {
			return nil, err
		}
		rightPII, err := v.analyzeStmt(s.Right)
		if err != nil {
			return nil, err
		}
		return mergeOutputPII(leftPII, rightPII), nil
	default:
		return nil, valErr(ErrCodeNotReadOnly, "only SELECT and UNION queries are allowed")
	}
}

type selectScope struct {
	aliasToRel  map[string]string
	rels        []string
	subqueryPII map[string]map[string]string
}

func (v *relValidator) analyzeSelect(sel *sqlparser.Select) ([]OutputPII, error) {
	scope := &selectScope{
		aliasToRel:  map[string]string{},
		subqueryPII: map[string]map[string]string{},
	}

	for _, te := range sel.From {
		if err := v.collectTableExpr(te, scope); err != nil {
			return nil, err
		}
	}
	if len(scope.rels) == 0 && len(scope.subqueryPII) == 0 {
		return nil, nil
	}

	if sel.Where != nil {
		if err := v.checkExprNoPII(sel.Where.Expr, scope); err != nil {
			return nil, err
		}
	}
	for _, te := range sel.From {
		if err := v.checkJoinConditionsNoPII(te, scope); err != nil {
			return nil, err
		}
	}
	for _, expr := range sel.GroupBy {
		if err := v.checkExprNoPII(expr, scope); err != nil {
			return nil, err
		}
	}
	if sel.Having != nil {
		if err := v.checkExprNoPII(sel.Having.Expr, scope); err != nil {
			return nil, err
		}
	}
	for _, ord := range sel.OrderBy {
		if err := v.checkExprNoPII(ord.Expr, scope); err != nil {
			return nil, err
		}
	}

	isDistinct := strings.TrimSpace(sel.Distinct) != ""
	var outPII []OutputPII
	pos := 0
	for _, se := range sel.SelectExprs {
		switch expr := se.(type) {
		case *sqlparser.StarExpr:
			cols, err := v.expandStar(expr, scope)
			if err != nil {
				return nil, err
			}
			for _, c := range cols {
				if c.handling == "block" {
					return nil, valErr(ErrCodePIIBlocked, fmt.Sprintf("column %q is blocked by PII policy; select explicit non-blocked columns instead of *", c.col))
				}
				if c.handling != "" {
					if isDistinct {
						return nil, valErr(ErrCodePIIBlocked, fmt.Sprintf("SELECT DISTINCT on masked PII column %q is not allowed", c.col))
					}
					outPII = append(outPII, OutputPII{Position: pos, Column: c.col, Handling: c.handling})
				}
				pos++
			}
		case *sqlparser.AliasedExpr:
			if col, ok := expr.Expr.(*sqlparser.ColName); ok {
				if col.Qualifier.IsEmpty() {
					cand := strings.ToLower(col.Name.String())
					if rel, isAlias := scope.aliasToRel[cand]; isAlias && rel != "" && v.relHasRestrictedPII(rel) {
						if !v.relHasColumn(rel, cand) {
							return nil, valErr(ErrCodePIIBlocked, "whole-row reference on a table with restricted PII is not allowed")
						}
					}
				}
				colName, handling, err := v.resolveColumnPII(col, scope)
				if err != nil {
					return nil, err
				}
				if handling == "block" {
					return nil, valErr(ErrCodePIIBlocked, fmt.Sprintf("column %q is blocked by PII policy", colName))
				}
				if handling != "" {
					if isDistinct {
						return nil, valErr(ErrCodePIIBlocked, fmt.Sprintf("SELECT DISTINCT on masked PII column %q is not allowed", colName))
					}
					outPII = append(outPII, OutputPII{Position: pos, Column: colName, Handling: handling})
				}
				pos++
				continue
			}
			if err := v.checkExprNoPII(expr.Expr, scope); err != nil {
				return nil, err
			}
			pos++
		default:
			return nil, valErr(ErrCodeParseError, "unsupported SELECT expression")
		}
	}
	return outPII, nil
}

func (v *relValidator) collectTableExpr(te sqlparser.TableExpr, scope *selectScope) error {
	switch t := te.(type) {
	case *sqlparser.AliasedTableExpr:
		switch src := t.Expr.(type) {
		case sqlparser.TableName:
			rel, schema, table, err := v.resolveAndCheckTable(src)
			if err != nil {
				return err
			}
			v.relations[rel] = true
			scope.rels = append(scope.rels, rel)
			alias := strings.ToLower(strings.TrimSpace(t.As.String()))
			if alias == "" {
				alias = table
			}
			scope.aliasToRel[alias] = rel
			if t.As.IsEmpty() {
				scope.aliasToRel[rel] = rel
			}
			if v.opts.RLSProvider != nil {
				pred, args, blocked := v.opts.RLSProvider(rel, v.nextArg)
				if blocked {
					return valErr(ErrCodeRLSUnavailable, fmt.Sprintf("cannot safely apply row-level security to %q", rel))
				}
				if pred != "" {
					v.rlsRewrites[t] = rlsRewrite{
						schema:    schema,
						relation:  table,
						alias:     alias,
						predicate: pred,
					}
					v.rlsArgs = append(v.rlsArgs, args...)
					v.nextArg += len(args)
					v.rlsApplied[rel] = true
				}
			}
		case *sqlparser.Subquery:
			subPII, err := v.analyzeStmt(src.Select)
			if err != nil {
				return err
			}
			alias := strings.ToLower(strings.TrimSpace(t.As.String()))
			if alias != "" && len(subPII) > 0 {
				m := map[string]string{}
				for _, p := range subPII {
					m[p.Column] = p.Handling
				}
				scope.subqueryPII[alias] = m
			}
		default:
			return valErr(ErrCodeNotReadOnly, "unsupported table source")
		}
	case *sqlparser.JoinTableExpr:
		if err := v.collectTableExpr(t.LeftExpr, scope); err != nil {
			return err
		}
		if err := v.collectTableExpr(t.RightExpr, scope); err != nil {
			return err
		}
	case *sqlparser.ParenTableExpr:
		for _, inner := range t.Exprs {
			if err := v.collectTableExpr(inner, scope); err != nil {
				return err
			}
		}
	default:
		return valErr(ErrCodeParseError, "unsupported FROM clause")
	}
	return nil
}

func (v *relValidator) checkJoinConditionsNoPII(te sqlparser.TableExpr, scope *selectScope) error {
	switch t := te.(type) {
	case *sqlparser.JoinTableExpr:
		if t.Condition.On != nil {
			if err := v.checkExprNoPII(t.Condition.On, scope); err != nil {
				return err
			}
		}
		for _, col := range t.Condition.Using {
			cn := &sqlparser.ColName{Name: col}
			if err := v.checkExprNoPII(cn, scope); err != nil {
				return err
			}
		}
		if err := v.checkJoinConditionsNoPII(t.LeftExpr, scope); err != nil {
			return err
		}
		return v.checkJoinConditionsNoPII(t.RightExpr, scope)
	case *sqlparser.ParenTableExpr:
		for _, inner := range t.Exprs {
			if err := v.checkJoinConditionsNoPII(inner, scope); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *relValidator) resolveAndCheckTable(tn sqlparser.TableName) (canonical, schema, table string, err error) {
	schema = strings.ToLower(strings.TrimSpace(tn.Qualifier.String()))
	table = strings.ToLower(strings.TrimSpace(tn.Name.String()))
	if table == "" {
		return "", "", "", valErr(ErrCodeParseError, "missing table name")
	}
	if schema != "" && datasources.IsForbiddenSystemSchema(schema) {
		return "", "", "", valErr(ErrCodeSchemaNotAllowed, fmt.Sprintf("schema %q is not allowed", schema))
	}
	if schema == "" {
		if len(v.opts.AllowedRelations) > 0 {
			var matches []string
			for rel := range v.opts.AllowedRelations {
				parts := strings.SplitN(rel, ".", 2)
				if len(parts) == 2 && parts[1] == table {
					matches = append(matches, parts[0])
				}
			}
			if len(matches) == 1 {
				schema = matches[0]
			} else if len(matches) > 1 {
				return "", "", "", valErr(ErrCodeTableNotAllowed, fmt.Sprintf("ambiguous table %q; qualify with schema.table", table))
			} else {
				return "", "", "", valErr(ErrCodeTableNotAllowed, fmt.Sprintf("table %q is not in the allowed list", table))
			}
		} else if len(v.allowedSchemas) == 1 {
			for s := range v.allowedSchemas {
				schema = s
			}
		} else {
			return "", "", "", valErr(ErrCodeSchemaNotAllowed, fmt.Sprintf("unqualified table %q requires an explicit schema", table))
		}
	}
	if datasources.IsForbiddenSystemSchema(schema) {
		return "", "", "", valErr(ErrCodeSchemaNotAllowed, fmt.Sprintf("schema %q is not allowed", schema))
	}
	if len(v.allowedSchemas) > 0 && !v.allowedSchemas[schema] {
		return "", "", "", valErr(ErrCodeSchemaNotAllowed, fmt.Sprintf("schema %q is not allowed", schema))
	}
	canonical = schema + "." + table
	if v.opts.AllowedRelations != nil && !v.opts.AllowedRelations[canonical] {
		return "", "", "", valErr(ErrCodeTableNotAllowed, fmt.Sprintf("table %q is not allowed", canonical))
	}
	return canonical, schema, table, nil
}

type expandedCol struct {
	col      string
	handling string
}

func (v *relValidator) expandStar(star *sqlparser.StarExpr, scope *selectScope) ([]expandedCol, error) {
	var targetRels []string
	if !star.TableName.IsEmpty() {
		qual := strings.ToLower(strings.TrimSpace(star.TableName.Name.String()))
		if !star.TableName.Qualifier.IsEmpty() {
			qual = strings.ToLower(star.TableName.Qualifier.String()) + "." + qual
		}
		rel, ok := scope.aliasToRel[qual]
		if !ok || rel == "" {
			return nil, valErr(ErrCodePIIBlocked, "SELECT * on subquery or unknown alias is not allowed; list explicit columns")
		}
		targetRels = []string{rel}
	} else {
		if len(scope.subqueryPII) > 0 {
			return nil, valErr(ErrCodePIIBlocked, "SELECT * over subqueries with PII is not allowed; list explicit columns")
		}
		targetRels = scope.rels
	}
	var out []expandedCol
	for _, rel := range targetRels {
		cols := v.opts.TableColumns[rel]
		if len(cols) == 0 {
			if v.relHasRestrictedPII(rel) || len(v.opts.TableColumns) > 0 {
				return nil, valErr(ErrCodePIIBlocked, fmt.Sprintf("SELECT * cannot be resolved for %q; list explicit columns", rel))
			}
			continue
		}
		piiMap := v.opts.PIICols[rel]
		for _, c := range cols {
			lc := strings.ToLower(c)
			out = append(out, expandedCol{col: lc, handling: piiMap[lc]})
		}
	}
	return out, nil
}

func (v *relValidator) resolveColumnPII(col *sqlparser.ColName, scope *selectScope) (string, string, error) {
	colName := strings.ToLower(strings.TrimSpace(col.Name.String()))
	if !col.Qualifier.IsEmpty() {
		qual := strings.ToLower(strings.TrimSpace(col.Qualifier.Name.String()))
		if !col.Qualifier.Qualifier.IsEmpty() {
			qual = strings.ToLower(col.Qualifier.Qualifier.String()) + "." + qual
		}
		if rel, ok := scope.aliasToRel[qual]; ok && rel != "" {
			return colName, v.opts.PIICols[rel][colName], nil
		}
		if sub, ok := scope.subqueryPII[qual]; ok {
			return colName, sub[colName], nil
		}
		return colName, "", nil
	}
	strictest := ""
	for _, rel := range scope.rels {
		if h := v.opts.PIICols[rel][colName]; piiSeverity(h) > piiSeverity(strictest) {
			strictest = h
		}
	}
	for _, sub := range scope.subqueryPII {
		if h := sub[colName]; piiSeverity(h) > piiSeverity(strictest) {
			strictest = h
		}
	}
	return colName, strictest, nil
}

func (v *relValidator) checkExprNoPII(expr sqlparser.Expr, scope *selectScope) error {
	var errOut error
	_ = sqlparser.Walk(func(node sqlparser.SQLNode) (bool, error) {
		if errOut != nil {
			return false, nil
		}
		switch n := node.(type) {
		case *sqlparser.Subquery:
			if _, err := v.analyzeStmt(n.Select); err != nil {
				errOut = err
			}
			return false, nil
		case *sqlparser.ColName:
			if n.Qualifier.IsEmpty() {
				cand := strings.ToLower(n.Name.String())
				if rel, isAlias := scope.aliasToRel[cand]; isAlias && rel != "" && v.relHasRestrictedPII(rel) && !v.relHasColumn(rel, cand) {
					errOut = valErr(ErrCodePIIBlocked, "whole-row reference on a table with restricted PII is not allowed")
					return false, nil
				}
			}
			colName, handling, err := v.resolveColumnPII(n, scope)
			if err != nil {
				errOut = err
				return false, nil
			}
			if handling != "" {
				errOut = valErr(ErrCodePIIBlocked, fmt.Sprintf("cannot use restricted PII column %q in expressions, filters, joins, or ordering", colName))
				return false, nil
			}
		}
		return true, nil
	}, expr)
	return errOut
}

func (v *relValidator) relHasRestrictedPII(rel string) bool {
	return len(v.opts.PIICols[rel]) > 0
}

func (v *relValidator) relHasColumn(rel, col string) bool {
	for _, c := range v.opts.TableColumns[rel] {
		if strings.EqualFold(c, col) {
			return true
		}
	}
	return false
}

func piiSeverity(h string) int {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "block":
		return 3
	case "redact":
		return 2
	case "mask":
		return 1
	default:
		return 0
	}
}

func mergeOutputPII(a, b []OutputPII) []OutputPII {
	byPos := map[int]OutputPII{}
	for _, p := range a {
		byPos[p.Position] = p
	}
	for _, p := range b {
		if cur, ok := byPos[p.Position]; !ok || piiSeverity(p.Handling) > piiSeverity(cur.Handling) {
			byPos[p.Position] = p
		}
	}
	out := make([]OutputPII, 0, len(byPos))
	for _, p := range byPos {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func extractTopLevelLimit(stmt sqlparser.Statement) (int, bool) {
	var lim *sqlparser.Limit
	switch s := stmt.(type) {
	case *sqlparser.Select:
		lim = s.Limit
	case *sqlparser.Union:
		lim = s.Limit
	}
	if lim == nil || lim.Rowcount == nil {
		return 0, false
	}
	val, ok := lim.Rowcount.(*sqlparser.SQLVal)
	if !ok || val.Type != sqlparser.IntVal {
		return 0, false
	}
	n, err := strconv.Atoi(string(val.Val))
	if err != nil {
		return 0, false
	}
	return n, true
}

func pgQuoteIdent(ident string) string {
	return "\"" + strings.ReplaceAll(ident, "\"", "\"\"") + "\""
}

func (v *relValidator) renderStmt(stmt sqlparser.Statement) string {
	switch s := stmt.(type) {
	case *sqlparser.Select:
		return v.renderSelect(s)
	case *sqlparser.Union:
		var b strings.Builder
		b.WriteString(v.renderStmt(s.Left))
		b.WriteByte(' ')
		b.WriteString(strings.ToUpper(s.Type))
		b.WriteByte(' ')
		b.WriteString(v.renderStmt(s.Right))
		if len(s.OrderBy) > 0 {
			b.WriteString(" ORDER BY ")
			b.WriteString(v.renderOrderBy(s.OrderBy))
		}
		if s.Limit != nil {
			b.WriteString(v.renderLimit(s.Limit))
		}
		return b.String()
	default:
		return ""
	}
}

func (v *relValidator) renderSelect(sel *sqlparser.Select) string {
	var b strings.Builder
	b.WriteString("SELECT ")
	if strings.TrimSpace(sel.Distinct) != "" {
		b.WriteString("DISTINCT ")
	}
	for i, se := range sel.SelectExprs {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(v.renderSelectExpr(se))
	}
	if len(sel.From) > 0 {
		b.WriteString(" FROM ")
		for i, te := range sel.From {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(v.renderTableExpr(te))
		}
	}
	if sel.Where != nil {
		b.WriteString(" WHERE ")
		b.WriteString(v.renderExpr(sel.Where.Expr))
	}
	if len(sel.GroupBy) > 0 {
		b.WriteString(" GROUP BY ")
		for i, g := range sel.GroupBy {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(v.renderExpr(g))
		}
	}
	if sel.Having != nil {
		b.WriteString(" HAVING ")
		b.WriteString(v.renderExpr(sel.Having.Expr))
	}
	if len(sel.OrderBy) > 0 {
		b.WriteString(" ORDER BY ")
		b.WriteString(v.renderOrderBy(sel.OrderBy))
	}
	if sel.Limit != nil {
		b.WriteString(v.renderLimit(sel.Limit))
	}
	return b.String()
}

func (v *relValidator) renderSelectExpr(se sqlparser.SelectExpr) string {
	switch e := se.(type) {
	case *sqlparser.StarExpr:
		if e.TableName.IsEmpty() {
			return "*"
		}
		if !e.TableName.Qualifier.IsEmpty() {
			return pgQuoteIdent(e.TableName.Qualifier.String()) + "." + pgQuoteIdent(e.TableName.Name.String()) + ".*"
		}
		return pgQuoteIdent(e.TableName.Name.String()) + ".*"
	case *sqlparser.AliasedExpr:
		out := v.renderExpr(e.Expr)
		if !e.As.IsEmpty() {
			out += " AS " + pgQuoteIdent(e.As.String())
		}
		return out
	default:
		return mysqlToPG(sqlparser.String(se))
	}
}

func (v *relValidator) renderTableExpr(te sqlparser.TableExpr) string {
	switch t := te.(type) {
	case *sqlparser.AliasedTableExpr:
		if rw, ok := v.rlsRewrites[t]; ok {
			return fmt.Sprintf("(SELECT * FROM %s.%s WHERE %s) AS %s",
				pgQuoteIdent(rw.schema), pgQuoteIdent(rw.relation), rw.predicate, pgQuoteIdent(rw.alias))
		}
		var base string
		switch src := t.Expr.(type) {
		case sqlparser.TableName:
			if !src.Qualifier.IsEmpty() {
				base = pgQuoteIdent(src.Qualifier.String()) + "." + pgQuoteIdent(src.Name.String())
			} else {
				base = pgQuoteIdent(src.Name.String())
			}
		case *sqlparser.Subquery:
			base = "(" + v.renderStmt(src.Select) + ")"
		}
		if !t.As.IsEmpty() {
			return base + " AS " + pgQuoteIdent(t.As.String())
		}
		return base
	case *sqlparser.JoinTableExpr:
		var b strings.Builder
		b.WriteString(v.renderTableExpr(t.LeftExpr))
		b.WriteByte(' ')
		b.WriteString(strings.ToUpper(t.Join))
		b.WriteByte(' ')
		b.WriteString(v.renderTableExpr(t.RightExpr))
		if t.Condition.On != nil {
			b.WriteString(" ON ")
			b.WriteString(v.renderExpr(t.Condition.On))
		} else if len(t.Condition.Using) > 0 {
			cols := make([]string, len(t.Condition.Using))
			for i, c := range t.Condition.Using {
				cols[i] = pgQuoteIdent(c.String())
			}
			b.WriteString(" USING (" + strings.Join(cols, ", ") + ")")
		}
		return b.String()
	case *sqlparser.ParenTableExpr:
		parts := make([]string, len(t.Exprs))
		for i, inner := range t.Exprs {
			parts[i] = v.renderTableExpr(inner)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	default:
		return mysqlToPG(sqlparser.String(te))
	}
}

func (v *relValidator) renderExpr(expr sqlparser.Expr) string {
	switch e := expr.(type) {
	case *sqlparser.Subquery:
		return "(" + v.renderStmt(e.Select) + ")"
	case *sqlparser.AndExpr:
		return v.renderExpr(e.Left) + " AND " + v.renderExpr(e.Right)
	case *sqlparser.OrExpr:
		return v.renderExpr(e.Left) + " OR " + v.renderExpr(e.Right)
	case *sqlparser.NotExpr:
		return "NOT " + v.renderExpr(e.Expr)
	case *sqlparser.ParenExpr:
		return "(" + v.renderExpr(e.Expr) + ")"
	case *sqlparser.ComparisonExpr:
		out := v.renderExpr(e.Left) + " " + strings.ToUpper(e.Operator) + " " + v.renderExpr(e.Right)
		if e.Escape != nil {
			out += " ESCAPE " + v.renderExpr(e.Escape)
		}
		return out
	case *sqlparser.RangeCond:
		return v.renderExpr(e.Left) + " " + strings.ToUpper(e.Operator) + " " + v.renderExpr(e.From) + " AND " + v.renderExpr(e.To)
	case *sqlparser.IsExpr:
		return v.renderExpr(e.Expr) + " " + strings.ToUpper(e.Operator)
	case *sqlparser.ExistsExpr:
		return "EXISTS (" + v.renderStmt(e.Subquery.Select) + ")"
	case *sqlparser.BinaryExpr:
		return v.renderExpr(e.Left) + " " + e.Operator + " " + v.renderExpr(e.Right)
	case *sqlparser.UnaryExpr:
		return e.Operator + v.renderExpr(e.Expr)
	case *sqlparser.FuncExpr:
		var b strings.Builder
		b.WriteString(e.Name.String())
		b.WriteByte('(')
		if e.Distinct {
			b.WriteString("DISTINCT ")
		}
		for i, arg := range e.Exprs {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(v.renderSelectExpr(arg))
		}
		b.WriteByte(')')
		return b.String()
	case *sqlparser.CaseExpr:
		var b strings.Builder
		b.WriteString("CASE ")
		if e.Expr != nil {
			b.WriteString(v.renderExpr(e.Expr))
			b.WriteByte(' ')
		}
		for _, w := range e.Whens {
			b.WriteString("WHEN ")
			b.WriteString(v.renderExpr(w.Cond))
			b.WriteString(" THEN ")
			b.WriteString(v.renderExpr(w.Val))
			b.WriteByte(' ')
		}
		if e.Else != nil {
			b.WriteString("ELSE ")
			b.WriteString(v.renderExpr(e.Else))
			b.WriteByte(' ')
		}
		b.WriteString("END")
		return b.String()
	case *sqlparser.ConvertExpr:
		return fmt.Sprintf("CAST(%s AS %s)", v.renderExpr(e.Expr), mysqlTypeToPG(e.Type))
	case *sqlparser.ColName:
		if !e.Qualifier.IsEmpty() {
			if !e.Qualifier.Qualifier.IsEmpty() {
				return pgQuoteIdent(e.Qualifier.Qualifier.String()) + "." + pgQuoteIdent(e.Qualifier.Name.String()) + "." + pgQuoteIdent(e.Name.String())
			}
			return pgQuoteIdent(e.Qualifier.Name.String()) + "." + pgQuoteIdent(e.Name.String())
		}
		return pgQuoteIdent(e.Name.String())
	case sqlparser.ValTuple:
		parts := make([]string, len(e))
		for i, item := range e {
			parts[i] = v.renderExpr(item)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	default:
		return mysqlToPG(sqlparser.String(expr))
	}
}

func (v *relValidator) renderOrderBy(ob sqlparser.OrderBy) string {
	parts := make([]string, len(ob))
	for i, o := range ob {
		dir := strings.ToUpper(o.Direction)
		if dir == "" {
			dir = "ASC"
		}
		parts[i] = v.renderExpr(o.Expr) + " " + dir
	}
	return strings.Join(parts, ", ")
}

func (v *relValidator) renderLimit(l *sqlparser.Limit) string {
	var b strings.Builder
	if l.Rowcount != nil {
		b.WriteString(" LIMIT ")
		b.WriteString(v.renderExpr(l.Rowcount))
	}
	if l.Offset != nil {
		b.WriteString(" OFFSET ")
		b.WriteString(v.renderExpr(l.Offset))
	}
	return b.String()
}

func mysqlTypeToPG(ct *sqlparser.ConvertType) string {
	t := strings.ToUpper(strings.TrimSpace(ct.Type))
	switch t {
	case "CHAR", "NCHAR", "VARCHAR":
		return "TEXT"
	case "SIGNED", "UNSIGNED", "INT", "INTEGER":
		return "BIGINT"
	case "DECIMAL":
		if ct.Length != nil {
			if ct.Scale != nil {
				return fmt.Sprintf("NUMERIC(%s,%s)", string(ct.Length.Val), string(ct.Scale.Val))
			}
			return fmt.Sprintf("NUMERIC(%s)", string(ct.Length.Val))
		}
		return "NUMERIC"
	default:
		return t
	}
}

func mysqlToPG(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSingle := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\'' {
			inSingle = !inSingle
			b.WriteByte(ch)
			continue
		}
		if !inSingle && ch == 0x60 {
			b.WriteByte('"')
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}
