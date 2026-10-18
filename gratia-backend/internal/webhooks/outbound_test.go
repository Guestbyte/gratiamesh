package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMatchSubscriptionFilters(t *testing.T) {
	agentID := uuid.New().String()
	filters, err := json.Marshal(map[string]string{"agent_id": agentID})
	require.NoError(t, err)

	require.True(t, MatchSubscriptionFilters(nil, map[string]any{"agent_id": agentID}))
	require.True(t, MatchSubscriptionFilters(filters, map[string]any{"agent_id": agentID}))
	require.False(t, MatchSubscriptionFilters(filters, map[string]any{"agent_id": uuid.New().String()}))
	require.False(t, MatchSubscriptionFilters(filters, map[string]any{}))
}

func TestBuildOutboundEnvelopeAndSign(t *testing.T) {
	id := uuid.New()
	env := BuildOutboundEnvelope(id, EventWebhookTest, map[string]any{"ping": true})
	body, err := MarshalOutboundBody(env)
	require.NoError(t, err)
	require.Contains(t, string(body), `"event":"webhook.test"`)

	headers := OutboundRequestHeaders(EventWebhookTest, id, body, "whsec_testsecret", time.Unix(1700000000, 0))
	require.Equal(t, EventWebhookTest, headers.Get(HeaderEvent))
	require.Equal(t, id.String(), headers.Get(HeaderDeliveryID))
	require.Equal(t, "1700000000", headers.Get(HeaderTimestamp))
	require.True(t, Verify(http.Header{
		HeaderSignature: {headers.Get(HeaderSignature)},
		HeaderTimestamp: {headers.Get(HeaderTimestamp)},
	}, body, "whsec_testsecret", time.Unix(1700000000, 0), DefaultSkew).OK)
}

func TestExecuteOutboundDelivery(t *testing.T) {
	var gotSig string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get(HeaderSignature)
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	id := uuid.New()
	body := []byte(`{"id":"` + id.String() + `","event":"webhook.test"}`)
	res := executeOutboundDelivery(t.Context(), srv.URL, EventWebhookTest, id, body, "whsec_testsecret", srv.Client())
	require.NoError(t, res.Err)
	require.Equal(t, http.StatusOK, res.HTTPStatus)
	require.NotEmpty(t, gotSig)
}

func TestDeliverOutboundPOSTRejectsLoopback(t *testing.T) {
	id := uuid.New()
	res := DeliverOutboundPOST(t.Context(), "http://127.0.0.1/hook", EventWebhookTest, id, []byte(`{}`), "whsec_testsecret")
	require.Error(t, res.Err)
	require.Contains(t, res.Err.Error(), "unsafe target url")
}

func TestClassifyDeliveryError(t *testing.T) {
	retry, perm := ClassifyDeliveryError(503, errTest("down"))
	require.True(t, retry)
	require.False(t, perm)

	retry, perm = ClassifyDeliveryError(400, errTest("bad"))
	require.False(t, retry)
	require.True(t, perm)

	retry, perm = ClassifyDeliveryError(429, errTest("rate"))
	require.True(t, retry)
	require.False(t, perm)
}

type errTest string

func (e errTest) Error() string { return string(e) }
