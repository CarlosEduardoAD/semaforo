package tests_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func TestWeighted_HTTPRequestsWithDebug(t *testing.T) {
	// Given: five real HTTP requests sharing a semaphore with two units.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ids := []string{"/A", "/B", "/C", "/D", "/E"}
	demo := &httpSemaphoreDemo{
		t: t, sem: semaphore.NewWeighted(2),
		gates:   make(map[string]chan struct{}),
		entered: make(chan string, len(ids)), attempted: make(chan struct{}, len(ids)),
	}
	for _, id := range ids {
		demo.gates[id] = make(chan struct{})
	}
	server := httptest.NewServer(demo)
	demo.client, demo.url = server.Client(), server.URL
	var wg sync.WaitGroup
	defer func() {
		// Cancel before joining workers or closing a server with blocked handlers.
		cancel()
		wg.Wait()
		server.Close()
	}()
	results := make(chan error, len(ids))
	startRequest := func(id string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- demo.request(ctx, id)
		}()
		select {
		case <-demo.attempted:
		case <-ctx.Done():
			t.Fatalf("request %s did not attempt acquisition: %v", id, ctx.Err())
		}
	}
	awaitEntry := func() string {
		select {
		case id := <-demo.entered:
			return id
		case <-ctx.Done():
			t.Fatalf("HTTP request did not reach the server: %v", ctx.Err())
			return ""
		}
	}

	// When: A and B occupy both units before the remaining requests start.
	startRequest(ids[0])
	active := []string{awaitEntry()}
	startRequest(ids[1])
	active = append(active, awaitEntry())
	t.Log("[TESTE] A e B chegaram ao servidor; as duas unidades estão ocupadas")
	for _, id := range ids[2:] {
		startRequest(id)
	}
	if demo.sem.TryAcquire(1) {
		t.Fatal("semaphore admitted work while both HTTP requests held capacity")
	}
	t.Log("[TESTE] C, D e E anunciaram suas tentativas; Acquire controla quando poderão iniciar HTTP")
	for range ids[2:] {
		id := active[0]
		active = active[1:]
		t.Logf("[TESTE] autorizando o servidor a responder %s; a goroutine devolverá sua unidade", id)
		close(demo.gates[id])
		active = append(active, awaitEntry())
	}
	for _, id := range active {
		close(demo.gates[id])
	}
	wg.Wait()

	// Then: every response succeeds and real HTTP concurrency never exceeds two.
	for range ids {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	demo.mu.Lock()
	peak, remaining := demo.peak, demo.active
	demo.mu.Unlock()
	if peak != 2 || remaining != 0 {
		t.Fatalf("HTTP peak=%d, remaining=%d; want peak=2, remaining=0", peak, remaining)
	}
	if !demo.sem.TryAcquire(2) {
		t.Fatal("completed HTTP requests did not return all capacity")
	}
	demo.sem.Release(2)
	t.Logf("[TESTE] final: %d chamadas concluídas; pico HTTP=%d; HTTP ativas=%d; capacidade recuperada=2", len(ids), peak, remaining)
}

// httpSemaphoreDemo owns the local server and its observable test events.
type httpSemaphoreDemo struct {
	t         *testing.T
	sem       *semaphore.Weighted
	client    *http.Client
	url       string
	gates     map[string]chan struct{}
	entered   chan string
	attempted chan struct{}
	mu        sync.Mutex
	active    int
	peak      int
}

func (d *httpSemaphoreDemo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Path
	d.mu.Lock()
	d.active++
	if d.active > d.peak {
		d.peak = d.active
	}
	d.t.Logf("[SERVIDOR %s] requisição recebida; HTTP ativas=%d", id, d.active)
	d.mu.Unlock()
	d.entered <- id
	defer func() {
		d.mu.Lock()
		d.active--
		d.t.Logf("[SERVIDOR %s] atendimento encerrado; HTTP ativas=%d", id, d.active)
		d.mu.Unlock()
	}()
	// A channel controls response timing; no sleeps or external services are needed.
	select {
	case <-d.gates[id]:
		if _, err := io.WriteString(w, id); err != nil {
			d.t.Errorf("writing response %s: %v", id, err)
		}
	case <-r.Context().Done():
	}
}

//nolint:nilaway // http.Client.Do guarantees a non-nil response and Body when err is nil; the pinned analyzer reports a false positive.
func (d *httpSemaphoreDemo) request(ctx context.Context, id string) error {
	d.t.Logf("[CLIENTE %s] tentando Acquire(ctx, 1); HTTP ainda não começou", id)
	d.attempted <- struct{}{}
	if err := d.sem.Acquire(ctx, 1); err != nil {
		return fmt.Errorf("request %s acquire: %w", id, err)
	}
	d.t.Logf("[CLIENTE %s] Acquire retornou; unidade reservada; iniciando HTTP", id)
	defer func() {
		d.t.Logf("[CLIENTE %s] chamando Release(1); outra goroutine poderá prosseguir", id)
		d.sem.Release(1)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.url+id, nil)
	if err != nil {
		return fmt.Errorf("request %s build: %w", id, err)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("request %s send: %w", id, err)
	}
	// Registered after Release's defer: the body is closed before capacity returns.
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			d.t.Errorf("closing response %s: %v", id, closeErr)
		}
		d.t.Logf("[CLIENTE %s] corpo da resposta fechado", id)
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("request %s read: %w", id, err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != id {
		return fmt.Errorf("request %s: status=%d body=%q", id, resp.StatusCode, body)
	}
	d.t.Logf("[CLIENTE %s] resposta HTTP %d lida; corpo=%q", id, resp.StatusCode, body)
	return nil
}
