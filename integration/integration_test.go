//go:build integration
// +build integration

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"sync"
	"testing"
	"time"
)

const baseURL = "http://localhost:8080"

func waitForHealthy(t *testing.T) {
	client := http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 30; i++ {
		resp, err := client.Get(baseURL + "/health")
		if err == nil && resp.StatusCode == 200 {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("service not healthy after timeout")
}

func login(t *testing.T, username, password string) string {
	payload := map[string]string{"username": username, "password": password}
	b, _ := json.Marshal(payload)
	resp, err := http.Post(baseURL+"/login", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := ioutil.ReadAll(resp.Body)
		t.Fatalf("login failed: %d %s", resp.StatusCode, string(body))
	}
	var res struct{ Token string `json:"token"` }
	json.NewDecoder(resp.Body).Decode(&res)
	return res.Token
}

func createDisbursement(t *testing.T, token, idempotencyKey string) (map[string]interface{}, http.Header) {
	payload := map[string]interface{}{
		"recipient_name": "Budi",
		"bank_name": "BCA",
		"account_number": "1234567890",
		"amount": 1250000,
		"note": "Pembayaran supplier",
	}
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", baseURL+"/disbursements", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if token != "" { req.Header.Set("Authorization", "Bearer "+token) }
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil { t.Fatalf("create request failed: %v", err) }
	defer resp.Body.Close()
	body, _ := ioutil.ReadAll(resp.Body)
	var out map[string]interface{}
	json.Unmarshal(body, &out)
	// If replayed, API returns raw cached body instead of wrapped structure; try to parse
	if resp.Header.Get("X-Idempotent-Replayed") == "true" {
		// parse as original created body
		var replay map[string]interface{}
		json.Unmarshal(body, &replay)
		return replay, resp.Header
	}
	return out, resp.Header
}

func TestIdempotencyReplay(t *testing.T) {
	// assumes docker-compose up -d has been run externally; wait for health
	waitForHealthy(t)
	operatorToken := login(t, "operator", "operator123")
	key := "11111111-1111-1111-1111-111111111111"
	first, _ := createDisbursement(t, operatorToken, key)
	second, h2 := createDisbursement(t, operatorToken, key)
	// compare ids (either created response or replayed)
	id1 := ""
	id2 := ""
	if v, ok := first["id"]; ok { id1 = v.(string) }
	if v, ok := second["id"]; ok { id2 = v.(string) }
	if id1 == "" || id2 == "" {
		// try other field name
		if v, ok := first["disbursement_id"]; ok { id1 = v.(string) }
		if v, ok := second["disbursement_id"]; ok { id2 = v.(string) }
	}
	if id1 == "" || id2 == "" {
		t.Fatalf("could not find id in responses: first=%v second=%v", first, second)
	}
	if id1 != id2 {
		t.Fatalf("idempotency failed: first id %s != second id %s", id1, id2)
	}
	if h2.Get("X-Idempotent-Replayed") != "true" {
		t.Fatalf("expected X-Idempotent-Replayed header on second response")
	}
}

func TestConcurrentApprove(t *testing.T) {
	waitForHealthy(t)
	operatorToken := login(t, "operator", "operator123")
	adminToken := login(t, "admin", "admin123")
	// create disbursement
	created, _ := createDisbursement(t, operatorToken, "")
	id := ""
	if v, ok := created["id"]; ok { id = v.(string) }
	if id == "" { if v, ok := created["disbursement_id"]; ok { id = v.(string) } }
	if id == "" { t.Fatalf("could not determine created id: %v", created) }

	wg := sync.WaitGroup{}
	wg.Add(2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			defer wg.Done()
			payload := map[string]interface{}{"status": "APPROVED", "note": "ok"}
			b, _ := json.Marshal(payload)
			req, _ := http.NewRequest("PATCH", baseURL+"/disbursements/"+id+"/status", bytes.NewReader(b))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+adminToken)
			client := http.Client{Timeout: 5 * time.Second}
			resp, err := client.Do(req)
			if err != nil {
				errs[idx] = err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				body, _ := ioutil.ReadAll(resp.Body)
				errs[idx] = fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
			}
		}(i)
	}
	wg.Wait()
	// exactly one should succeed and the other should be error (400 or similar)
	successCount := 0
	for _, e := range errs {
		if e == nil { successCount++ }
	}
	if successCount != 1 {
		t.Fatalf("expected 1 success and 1 failure on concurrent approve, got successCount=%d, errs=%v", successCount, errs)
	}
}
