package dotenv_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const testActionDecrypt = "decrypt"

func retrieveServer(t *testing.T, body string, gotBody map[string]any, gotPath *string) (client *dotenv.Client, closeServer func()) {
	t.Helper()
	client, server := newOrgTestServer(func(w http.ResponseWriter, r *http.Request) {
		*gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		writeBody(t, w, body)
	})
	return client, server.Close
}

func TestRetrieve_Levels(t *testing.T) {
	gotBody := map[string]any{}
	var gotPath string
	client, closeServer := retrieveServer(t, `{
		"data":{"type":"secrets","attributes":{"encrypted":true,"format":"env","levels":{
			"project":{"id":11,"encrypted":true,"content":"CIPHER-P","source":"myproj"},
			"target":{"id":12,"encrypted":true,"content":"CIPHER-T","source":"prod"}
		}}},
		"meta":{"api_path":"api/v1/test-org/secrets/retrieve","format":"env","merged":"false",
			"timestamp":"2026-01-01T00:00:00+00:00","hierarchy":{"project":"myproj","target":"prod","environment":null},
			"action":"read","filters":[]}
	}`, gotBody, &gotPath)
	defer closeServer()

	out, resp, err := client.Secrets.Retrieve(context.Background(), dotenv.RetrieveParams{
		Project: testProject, Target: testTarget, Merge: "false", Raw: true,
	})
	require.NoError(t, err)
	closeBody(resp)

	assert.Equal(t, "/api/v1/test-org/secrets/retrieve", gotPath)
	assert.Equal(t, "read", gotBody["action"])
	assert.NotContains(t, gotBody, "raw")

	attrs := out.Data.Attributes
	assert.Equal(t, testTypeSecrets, out.Data.Type)
	assert.True(t, attrs.Encrypted)
	assert.Empty(t, attrs.Content)
	require.Len(t, attrs.Levels, 2)
	assert.Equal(t, 11, attrs.Levels[testLevelProject].ID)
	assert.Equal(t, "CIPHER-P", attrs.Levels[testLevelProject].Content)
	assert.Equal(t, 12, attrs.Levels["target"].ID)
	assert.Equal(t, testProject, out.Meta.Hierarchy.Project)
	require.NotNil(t, out.Meta.Hierarchy.Target)
	assert.Equal(t, testTarget, *out.Meta.Hierarchy.Target)
	assert.Nil(t, out.Meta.Hierarchy.Environment)
}

func TestRetrieve_MergedContent(t *testing.T) {
	gotBody := map[string]any{}
	var gotPath string
	client, closeServer := retrieveServer(t, `{
		"data":{"type":"secrets","attributes":{"encrypted":false,"format":"env","content":"A=1\nB=2\n"}},
		"meta":{"api_path":"api/v1/test-org/secrets/retrieve","format":"env","merged":"true",
			"timestamp":"2026-01-01T00:00:00+00:00","hierarchy":{"project":"myproj","target":null,"environment":null},
			"action":"decrypt","filters":{"names":["A"]}}
	}`, gotBody, &gotPath)
	defer closeServer()

	params := dotenv.RetrieveParams{Project: testProject, Action: testActionDecrypt, Merge: "true"}
	params.Filters.Names = []string{"A"}
	out, resp, err := client.Secrets.Retrieve(context.Background(), params)
	require.NoError(t, err)
	closeBody(resp)

	assert.Equal(t, testActionDecrypt, gotBody["action"])
	assert.Equal(t, "true", gotBody["merge"])
	assert.Equal(t, "A=1\nB=2\n", out.Data.Attributes.Content)
	assert.Empty(t, out.Data.Attributes.Levels)
	assert.Equal(t, "true", out.Meta.Merged)
	assert.Equal(t, testActionDecrypt, out.Meta.Action)
}
