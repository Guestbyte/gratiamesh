package agents

import "testing"

func TestNormalizeToolArguments_coercesLimitString(t *testing.T) {
	params := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"limit": map[string]interface{}{"type": "integer", "minimum": float64(1), "maximum": float64(50)},
		},
	}
	out := NormalizeToolArguments(params, `{"limit":"30"}`)
	if err := ValidateToolArguments(params, out); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeToolArguments_discoverQueryAlias(t *testing.T) {
	params := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"query": map[string]interface{}{"type": "string"},
		},
		"required": []interface{}{"query"},
	}
	out := NormalizeToolArguments(params, `{"search":"list llms"}`)
	if err := ValidateToolArguments(params, out); err != nil {
		t.Fatal(err)
	}
}

func TestValidateToolArguments_listLLMsSchema(t *testing.T) {
	params := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"limit": map[string]interface{}{
				"type":    "integer",
				"minimum": float64(1),
				"maximum": float64(50),
			},
		},
	}
	cases := map[string]bool{
		`{}`:                 true,
		`{"limit":30}`:       true,
		`{"limit":30.0}`:     true,
		`{"limit":"30"}`:     true,
		`{"query":"llms"}`:   true,
		`null`:               false,
		`{"limit":null}`:     false,
		`{"foo":1}`:          true,
		`[]`:                 false,
		`{"limit":0}`:        false,
		`{"limit":51}`:       false,
	}
	for args, wantOK := range cases {
		err := ValidateToolArguments(params, args)
		gotOK := err == nil
		if gotOK != wantOK {
			t.Fatalf("args=%q ok=%v want=%v err=%v", args, gotOK, wantOK, err)
		}
	}
}
