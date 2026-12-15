package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"uuid"

	"hse-market/internal/shared/contracts"
	"hse-market/internal/shared/domain"
)

const requestGroup = "payments-payment-requests-v1"

type market struct {
	client  *http.Client
	baseURL string
}

type order struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type account struct {
	ID      string `json:"id"`
	Balance int64  `json:"balance"`
}

func TestMarket(t *testing.T) {
	if os.Getenv("MARKET_E2E") != "1" {
		t.Skip("set MARKET_E2E=1 to test the running Compose stack")
	}

	port := os.Getenv("GATEWAY_PORT")
	if port == "" {
		port = "8080"
	}
	m := market{
		client:  &http.Client{Timeout: 5 * time.Second},
		baseURL: "http://127.0.0.1:" + port,
	}
	m.call(t, http.MethodGet, "/healthz", "", nil, http.StatusNoContent, nil)

	t.Run("purchase and replay", func(t *testing.T) {
		user := uuid.New().String()
		m.openAccount(t, user)
		m.call(t, http.MethodPost, "/api/accounts", user, nil, http.StatusConflict, nil)
		m.call(t, http.MethodPost, "/api/accounts/top-up", user, map[string]int64{"amount": 0}, http.StatusBadRequest, nil)
		m.topUp(t, user, 100_000)
		id := m.createOrder(t, user, 40_000)
		m.waitForOrder(t, user, id, "FINISHED")
		m.wantBalance(t, user, 60_000)
		m.call(t, http.MethodGet, "/api/orders/"+id, uuid.New().String(), nil, http.StatusNotFound, nil)
		var orders []order
		m.call(t, http.MethodGet, "/api/orders", user, nil, http.StatusOK, &orders)
		if len(orders) != 1 || orders[0].ID != id {
			t.Fatalf("unexpected orders: %+v", orders)
		}

		m.replayPayment(t, user, id, 40_000)
		m.wantBalance(t, user, 60_000)
	})

	t.Run("decline payment", func(t *testing.T) {
		user := uuid.New().String()
		id := m.createOrder(t, user, 1_000)
		m.waitForOrder(t, user, id, "CANCELLED")
		m.call(t, http.MethodGet, "/api/accounts/balance", user, nil, http.StatusNotFound, nil)

		m.openAccount(t, user)
		m.topUp(t, user, 999)
		id = m.createOrder(t, user, 1_000)
		m.waitForOrder(t, user, id, "CANCELLED")
		m.wantBalance(t, user, 999)
	})

	t.Run("concurrent top-ups and orders", func(t *testing.T) {
		user := uuid.New().String()
		m.openAccount(t, user)
		m.topUp(t, user, 20_000)
		t.Run("operations", func(t *testing.T) {
			for i := range 12 {
				t.Run(fmt.Sprintf("top-up %d", i), func(t *testing.T) {
					t.Parallel()
					m.topUp(t, user, 2_000)
				})
				t.Run(fmt.Sprintf("order %d", i), func(t *testing.T) {
					t.Parallel()
					id := m.createOrder(t, user, 1_000)
					m.waitForOrder(t, user, id, "FINISHED")
				})
			}
		})
		m.wantBalance(t, user, 32_000)
	})

	t.Run("concurrent orders cannot overdraw", func(t *testing.T) {
		user := uuid.New().String()
		m.openAccount(t, user)
		m.topUp(t, user, 3_000)
		var outcomes [8]string
		t.Run("orders", func(t *testing.T) {
			for i := range outcomes {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					id := m.createOrder(t, user, 1_000)
					outcomes[i] = m.waitForOrder(t, user, id, "")
				})
			}
		})

		charged := 0
		for _, outcome := range outcomes {
			if outcome == "FINISHED" {
				charged++
			} else if outcome != "CANCELLED" {
				t.Fatalf("unexpected payment outcome %q", outcome)
			}
		}
		if charged != 3 {
			t.Fatalf("charged %d orders, expected 3", charged)
		}
		m.wantBalance(t, user, 0)
	})
}

func (m market) openAccount(t *testing.T, user string) {
	t.Helper()
	var opened account
	m.call(t, http.MethodPost, "/api/accounts", user, nil, http.StatusCreated, &opened)
	if _, err := domain.ParseID(opened.ID); err != nil || opened.Balance != 0 {
		t.Fatalf("invalid account: %+v", opened)
	}
}

func (m market) topUp(t *testing.T, user string, amount int64) {
	t.Helper()
	m.call(t, http.MethodPost, "/api/accounts/top-up", user, map[string]int64{"amount": amount}, http.StatusOK, nil)
}

func (m market) wantBalance(t *testing.T, user string, want int64) {
	t.Helper()
	var state account
	m.call(t, http.MethodGet, "/api/accounts/balance", user, nil, http.StatusOK, &state)
	if state.Balance != want {
		t.Fatalf("balance = %d, expected %d", state.Balance, want)
	}
}

func (m market) createOrder(t *testing.T, user string, amount int64) string {
	t.Helper()
	var created order
	m.call(t, http.MethodPost, "/api/orders", user, map[string]any{
		"amount": amount, "description": "Термос",
	}, http.StatusCreated, &created)
	if _, err := domain.ParseID(created.ID); err != nil || created.Status != "NEW" {
		t.Fatalf("invalid order: %+v", created)
	}
	return created.ID
}

func (m market) waitForOrder(t *testing.T, user, id, expectedStatus string) string {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		var current order
		m.call(t, http.MethodGet, "/api/orders/"+id, user, nil, http.StatusOK, &current)
		if current.Status != "NEW" {
			if expectedStatus != "" && current.Status != expectedStatus {
				t.Fatalf("status = %q, expected %q", current.Status, expectedStatus)
			}
			return current.Status
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("order %s did not reach a final status", id)
	return ""
}

func (m market) replayPayment(t *testing.T, user, id string, amount int64) {
	t.Helper()
	query := fmt.Sprintf("SELECT event_id FROM payment_inbox WHERE order_id = '%s' AND processed_at IS NOT NULL", id)
	eventIDText := composeExec(t, "", "payments-db", "psql", "-U", "payments", "-d", "payments", "-Atc", query)
	eventID, err := domain.ParseID(strings.TrimSpace(eventIDText))
	if err != nil {
		t.Fatalf("read original event ID: %v", err)
	}
	orderID, _ := domain.ParseID(id)
	userID, _ := domain.ParseID(user)
	request := contracts.PaymentRequested{EventID: eventID, OrderID: orderID, UserID: userID, Amount: amount}
	original, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	request.EventID = domain.NewID()
	duplicate, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	records := fmt.Sprintf("%s|%s\n%s|%s\n", id, original, id, duplicate)
	composeExec(t, records, "kafka", "/opt/kafka/bin/kafka-console-producer.sh",
		"--bootstrap-server", "kafka:9092", "--topic", contracts.PaymentRequestedTopic,
		"--sync", "--property", "parse.key=true", "--property", "key.separator=|")

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		offsets := composeExec(t, "", "kafka", "/opt/kafka/bin/kafka-consumer-groups.sh",
			"--bootstrap-server", "kafka:9092", "--describe", "--group", requestGroup)
		if replayConsumed(offsets) {
			idAfterReplay := composeExec(t, "", "payments-db", "psql", "-U", "payments", "-d", "payments", "-Atc", query)
			if strings.TrimSpace(idAfterReplay) != eventID.String() {
				t.Fatalf("unexpected payment inbox after replay: %q", idAfterReplay)
			}
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("Kafka offsets did not catch up after replay")
}

func replayConsumed(report string) bool {
	consumed := false
	for line := range strings.SplitSeq(report, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 6 && fields[0] == requestGroup && fields[1] == contracts.PaymentRequestedTopic {
			// Partitions that never received a record may have no committed offset.
			if fields[4] == "0" {
				continue
			}
			if fields[5] != "0" {
				return false
			}
			consumed = true
		}
	}
	return consumed
}

func composeExec(t *testing.T, input string, args ...string) string {
	t.Helper()
	// go test starts the test in the integration package directory.
	command := exec.CommandContext(t.Context(), "docker", append([]string{"compose", "exec", "-T"}, args...)...)
	command.Dir = ".."
	command.Stdin = strings.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", command, err, output)
	}
	return string(output)
}

func (m market) call(t *testing.T, method, path, user string, body any, status int, result any) {
	t.Helper()
	var stream io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		stream = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, m.baseURL+path, stream)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-User-ID", user)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s %s: HTTP %d, expected %d: %s", method, path, resp.StatusCode, status, data)
	}
	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			t.Fatal(err)
		}
	}
}
