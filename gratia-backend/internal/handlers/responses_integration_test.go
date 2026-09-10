package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/responses"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestPrepareResponsesBifrost_RewritesModel(t *testing.T) {
	initResponsesDB(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, "bifrost-rewrite")

	raw := []byte(`{"model":"` + llm.Name + `","input":"hi","store":false}`)
	gotLLM, out, body, err := prepareResponsesBifrost(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if gotLLM.ID != llm.ID {
		t.Fatalf("llm id mismatch")
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatal(err)
	}
	model, _ := payload["model"].(string)
	if model == llm.Name {
		t.Fatalf("expected bifrost model id, got name %q", model)
	}
	if body.Model != llm.Name {
		t.Fatalf("body model=%q", body.Model)
	}
}

func TestPrepareResponsesBifrost_DisabledLLM(t *testing.T) {
	initResponsesDB(t)
	queries := db.New(db.Pool)
	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "resp-disabled-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o-mini",
		APIKey: pgtype.Text{String: "sk-test", Valid: true}, Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupLLM(t, queries, llm.ID)

	_, _, _, err = prepareResponsesBifrost(context.Background(), []byte(`{"model":"`+llm.Name+`","input":"hi"}`))
	if err == nil || err.Error() != "model disabled" {
		t.Fatalf("err=%v", err)
	}
}

func TestPrepareResponsesBifrost_NoAPIKey(t *testing.T) {
	initResponsesDB(t)
	queries := db.New(db.Pool)
	llm, err := queries.CreateLLM(context.Background(), db.CreateLLMParams{
		Name: "resp-nokey-" + uuid.New().String()[:8], Provider: "openai", ModelName: "gpt-4o-mini", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupLLM(t, queries, llm.ID)

	_, _, _, err = prepareResponsesBifrost(context.Background(), []byte(`{"model":"`+llm.Name+`","input":"hi"}`))
	if err == nil {
		t.Fatal("expected api key error")
	}
}

func TestBuildQuotaSubjects_LLM(t *testing.T) {
	llmID := uuid.New()
	subjects := buildQuotaSubjects(chatTarget{
		kind: chatTargetLLM,
		llm:  db.GratiaLLM{ID: llmID},
	})
	if !subjects.LLMID.Valid || subjects.LLMID.UUID != llmID {
		t.Fatalf("llm subject: %+v", subjects)
	}
}

func TestBuildQuotaSubjects_Agent(t *testing.T) {
	agentID := uuid.New()
	llmID := uuid.New()
	subjects := buildQuotaSubjects(chatTarget{
		kind: chatTargetAgent,
		agent: db.GratiaAgent{
			ID:    agentID,
			LLMID: uuid.NullUUID{UUID: llmID, Valid: true},
		},
	})
	if !subjects.AgentID.Valid || subjects.AgentID.UUID != agentID {
		t.Fatalf("agent subject: %+v", subjects)
	}
	if !subjects.LLMID.Valid || subjects.LLMID.UUID != llmID {
		t.Fatalf("llm subject: %+v", subjects)
	}
}

func TestResponsesStore_InsertAndGet(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	publicID := responses.NewPublicResponseID()
	output := []byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"stored"}]}]}`)
	usage := []byte(`{"input_tokens":1,"output_tokens":2,"total_tokens":3}`)
	msgs, _ := json.Marshal([]map[string]string{{"role": "user", "content": "hi"}, {"role": "assistant", "content": "stored"}})

	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: publicID, UserID: userID, ModelPublic: "agent:test",
		Status: "completed", InputJSON: []byte(`"hi"`), OutputJSON: output,
		UsageJSON: usage, MessagesAfter: msgs, ExpiresAt: responses.DefaultExpiresAt(time.Now()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteResponseRecordByPublicIDForUser(context.Background(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: publicID, UserID: userID,
		})
	})

	rec, err := responses.GetRecordForUser(context.Background(), queries, publicID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.PublicID != publicID {
		t.Fatalf("public id=%q", rec.PublicID)
	}
	body, err := responses.RecordToResponseJSON(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte("stored")) {
		t.Fatalf("body=%s", body)
	}

	recHTTP := httptest.NewRecorder()
	GetResponse(recHTTP, responsesChiRequest(http.MethodGet, "/v1/responses/{id}", publicID, nil, userID))
	if recHTTP.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", recHTTP.Code, recHTTP.Body.String())
	}
}

func TestDeleteResponse_GMId(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	publicID := responses.NewPublicResponseID()
	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: publicID, UserID: userID, ModelPublic: "agent:test", Status: "completed",
		InputJSON: []byte(`"x"`), OutputJSON: []byte(`[]`), UsageJSON: []byte(`{}`),
		MessagesAfter: []byte(`[]`), ExpiresAt: responses.DefaultExpiresAt(time.Now()),
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	DeleteResponse(rec, responsesChiRequest(http.MethodDelete, "/v1/responses/{id}", publicID, nil, userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	_, err = responses.GetRecordForUser(context.Background(), queries, publicID, userID)
	if err != responses.ErrResponseNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestResponsesMultiTurn_PreviousResponseID(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, "mt-"+uuid.New().String()[:6])
	indicator := "resp-mt-" + uuid.New().String()[:8]
	agent := createTestAgent(t, queries, llm.ID, indicator)

	msgsAfter, _ := responses.MessagesToJSON([]*schema.Message{
		{Role: schema.User, Content: "My color is blue"},
		{Role: schema.Assistant, Content: "Noted"},
	})
	prevID := responses.NewPublicResponseID()
	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: prevID, UserID: userID,
		AgentID: uuid.NullUUID{UUID: agent.ID, Valid: true},
		ModelPublic: "agent:" + indicator, Status: "completed",
		InputJSON: []byte(`"My color is blue"`), OutputJSON: []byte(`[]`), UsageJSON: []byte(`{}`),
		MessagesAfter: msgsAfter, ExpiresAt: responses.DefaultExpiresAt(time.Now()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteResponseRecordByPublicIDForUser(context.Background(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: prevID, UserID: userID,
		})
	})

	history, _, err := loadResponsesHistory(context.Background(), queries, userID, responses.RequestBody{
		Model: "agent:" + indicator, PreviousResponseID: prevID,
	}, agent)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) < 2 {
		t.Fatalf("expected history, got %d", len(history))
	}
}

func TestResponsesMultiTurn_ModelMismatch_400(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, "mm-"+uuid.New().String()[:6])
	agentA := createTestAgent(t, queries, llm.ID, "resp-a-"+uuid.New().String()[:6])
	agentB := createTestAgent(t, queries, llm.ID, "resp-b-"+uuid.New().String()[:6])

	prevID := responses.NewPublicResponseID()
	msgsAfter, _ := responses.MessagesToJSON([]*schema.Message{{Role: schema.User, Content: "x"}})
	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: prevID, UserID: userID,
		AgentID: uuid.NullUUID{UUID: agentA.ID, Valid: true},
		ModelPublic: "agent:" + agentA.Indicator, Status: "completed",
		InputJSON: []byte(`"x"`), OutputJSON: []byte(`[]`), UsageJSON: []byte(`{}`),
		MessagesAfter: msgsAfter, ExpiresAt: responses.DefaultExpiresAt(time.Now()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteResponseRecordByPublicIDForUser(context.Background(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: prevID, UserID: userID,
		})
	})

	_, _, err = loadResponsesHistory(context.Background(), queries, userID, responses.RequestBody{
		Model: "agent:" + agentB.Indicator, PreviousResponseID: prevID,
	}, agentB)
	if err != errResponsesModelMismatch {
		t.Fatalf("expected model mismatch, got %v", err)
	}
}

func TestLoadHistoryForUser_WrongUser_NotFound(t *testing.T) {
	ownerID := testUserID(t)
	queries := db.New(db.Pool)
	publicID := responses.NewPublicResponseID()
	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: publicID, UserID: ownerID, ModelPublic: "agent:test", Status: "completed",
		InputJSON: []byte(`"x"`), OutputJSON: []byte(`[]`), UsageJSON: []byte(`{}`),
		MessagesAfter: []byte(`[]`), ExpiresAt: responses.DefaultExpiresAt(time.Now()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteResponseRecordByPublicIDForUser(context.Background(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: publicID, UserID: ownerID,
		})
	})

	_, _, _, err = responses.LoadHistoryForUser(context.Background(), queries, publicID, uuid.New())
	if err != responses.ErrResponseNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestGetResponse_Expired_404(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	publicID := responses.NewPublicResponseID()
	_, err := responses.InsertRecord(context.Background(), queries, responses.RecordParams{
		PublicID: publicID, UserID: userID, ModelPublic: "agent:test", Status: "completed",
		InputJSON: []byte(`"x"`), OutputJSON: []byte(`[]`), UsageJSON: []byte(`{}`),
		MessagesAfter: []byte(`[]`), ExpiresAt: time.Now().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = queries.DeleteResponseRecordByPublicIDForUser(context.Background(), db.DeleteResponseRecordByPublicIDForUserParams{
			PublicID: publicID, UserID: userID,
		})
	})

	rec := httptest.NewRecorder()
	GetResponse(rec, responsesChiRequest(http.MethodGet, "/v1/responses/{id}", publicID, nil, userID))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("expired")) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestConversationCreateGetDelete(t *testing.T) {
	userID := testUserID(t)

	rec := httptest.NewRecorder()
	CreateConversation(rec, responsesRequest(http.MethodPost, "/v1/conversations", bytes.NewReader([]byte(`{"metadata":{"e2e":true}}`)), userID))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	getRec := httptest.NewRecorder()
	GetConversation(getRec, responsesChiRequest(http.MethodGet, "/v1/conversations/{id}", created.ID, nil, userID))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status=%d", getRec.Code)
	}

	delRec := httptest.NewRecorder()
	DeleteConversation(delRec, responsesChiRequest(http.MethodDelete, "/v1/conversations/{id}", created.ID, nil, userID))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status=%d", delRec.Code)
	}
}

func TestCreateResponse_AgentToolsInBody_400(t *testing.T) {
	userID := testUserID(t)
	rec := httptest.NewRecorder()
	body := []byte(`{"model":"agent:any","input":"hi","tools":[{"type":"function","name":"x"}]}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body), userID))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}