package service

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type poolDashboardGrantStub struct {
	allow     bool
	allowBody bool
	replaces  *int
}

func (s poolDashboardGrantStub) ListAccessByUser(context.Context, int64) ([]PoolDashboardAccess, error) {
	return nil, nil
}
func (s poolDashboardGrantStub) HasAccess(context.Context, int64, int64) (bool, bool, error) {
	return s.allow, s.allowBody, nil
}
func (s poolDashboardGrantStub) ListGrantedUsers(context.Context, int64) ([]PoolDashboardGrantUser, error) {
	return nil, nil
}
func (s poolDashboardGrantStub) ReplaceGrants(context.Context, int64, []int64, []int64) error {
	if s.replaces != nil {
		*s.replaces++
	}
	return nil
}

type poolDashboardGroupStub struct{ GroupRepository }

func (poolDashboardGroupStub) GetByID(_ context.Context, id int64) (*Group, error) {
	return &Group{ID: id, Name: "pool"}, nil
}

type poolDashboardAccountStub struct {
	AccountRepository
	accounts []Account
}

func (s poolDashboardAccountStub) ListByGroup(context.Context, int64) ([]Account, error) {
	return s.accounts, nil
}

type poolDashboardUsageLookupStub struct {
	UsageLogRepository
	requestID string
	found     bool
}

func (s poolDashboardUsageLookupStub) FindUpstreamRequestID(context.Context, string, int64, int64) (string, bool, error) {
	return s.requestID, s.found, nil
}

type poolDashboardRoundTripper func(*http.Request) (*http.Response, error)

func (f poolDashboardRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func poolDashboardResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    &http.Request{URL: &url.URL{}},
	}
}

func newPoolDashboardTestService(grants PoolDashboardGrantRepository, accounts []Account, usageRepo UsageLogRepository, roundTrip poolDashboardRoundTripper) *PoolDashboardService {
	svc := NewPoolDashboardService(grants, poolDashboardAccountStub{accounts: accounts}, nil, usageRepo)
	if roundTrip != nil {
		svc.client = &http.Client{Transport: roundTrip}
	}
	return svc
}

func TestValidatePoolDashboardBaseURLRejectsUnsafeTargets(t *testing.T) {
	for _, value := range []string{
		"http://vm.token5.vip",
		"https://127.0.0.1",
		"https://vm.token5.vip.attacker.example",
		"https://user:pass@vm.token5.vip",
		"https://vm.token5.vip/?next=http://127.0.0.1",
		"https://vm.token5.vip/private/path",
	} {
		if _, err := validatePoolDashboardBaseURL(value); err == nil {
			t.Errorf("expected unsafe URL to be rejected: %q", value)
		}
	}
	if _, err := validatePoolDashboardBaseURL("https://vm.token5.vip/v1"); err != nil {
		t.Fatalf("expected documented host with /v1 prefix to be accepted, got %v", err)
	}
}

func TestValidatePoolDashboardAccountCredentialsRequiresToken5Key(t *testing.T) {
	for _, apiKey := range []string{"", "ordinary-key", "sk-vm-test\r\nInjected: true"} {
		account := &Account{Credentials: map[string]any{"base_url": "https://vm.token5.vip", "api_key": apiKey}}
		if err := validatePoolDashboardAccountCredentials(account); err == nil {
			t.Errorf("expected invalid API key to be rejected: %q", apiKey)
		}
	}
	account := &Account{Credentials: map[string]any{"base_url": "https://vm.token5.vip", "api_key": "sk-vm-test"}}
	if err := validatePoolDashboardAccountCredentials(account); err != nil {
		t.Fatalf("expected documented API key to be accepted, got %v", err)
	}
}

func TestPoolDashboardUsageRequiresGrantAndUsesAccountKeyServerSide(t *testing.T) {
	called := false
	account := Account{Credentials: map[string]any{"base_url": "https://vm.token5.vip", "api_key": "sk-vm-pool-secret"}}
	service := newPoolDashboardTestService(poolDashboardGrantStub{allow: true}, []Account{account}, nil, func(req *http.Request) (*http.Response, error) {
		called = true
		if req.URL.Host != "vm.token5.vip" || req.URL.Path != "/api/accounts/usage" || req.URL.Query().Get("fresh") != "1" {
			t.Errorf("unexpected request target: %s", req.URL.String())
		}
		if got := req.Header.Get("Authorization"); got != "Bearer sk-vm-pool-secret" {
			t.Errorf("authorization header did not use account credential: %q", got)
		}
		return poolDashboardResponse(http.StatusOK, `{"ok":true,"data":{"accounts":[{"status":"running"}]}}`), nil
	})
	got, err := service.Usage(context.Background(), 8, 3, true)
	if err != nil {
		t.Fatalf("usage returned error: %v", err)
	}
	if !called || strings.Contains(string(got), "sk-vm-pool-secret") || !strings.Contains(string(got), `"status":"running"`) {
		t.Fatalf("unexpected result/call state: called=%v data=%s", called, got)
	}
}

func TestPoolDashboardTraceMapsLocalRequestAndRestrictsBody(t *testing.T) {
	requests := 0
	account := Account{Credentials: map[string]any{"base_url": "https://vm.token5.vip", "api_key": "sk-vm-pool-secret"}}
	usage := poolDashboardUsageLookupStub{requestID: "req_provider-id", found: true}
	service := newPoolDashboardTestService(poolDashboardGrantStub{allow: true, allowBody: true}, []Account{account}, usage, func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Header.Get("Authorization") != "Bearer sk-vm-pool-secret" {
			t.Errorf("missing server-side upstream credential")
		}
		switch req.URL.Path {
		case "/api/messages/req_provider-id":
			return poolDashboardResponse(http.StatusOK, `{"ok":true,"data":{"messageId":"req_provider-id","traces":[{"requestId":"local-upstream-request"}]}}`), nil
		case "/api/requests/local-upstream-request":
			if req.URL.Query().Get("include") != "body" {
				t.Errorf("expected archived body query, got %q", req.URL.RawQuery)
			}
			return poolDashboardResponse(http.StatusOK, `{"ok":true,"data":{"requestStored":true,"content":{"responseBody":"secret prompt"}}}`), nil
		default:
			t.Errorf("unexpected upstream path: %s", req.URL.Path)
			return poolDashboardResponse(http.StatusNotFound, `{"ok":false}`), nil
		}
	})
	got, err := service.Trace(context.Background(), 8, 3, "platform-local-id", true)
	if err != nil {
		t.Fatalf("trace returned error: %v", err)
	}
	if requests != 2 || !strings.Contains(string(got), `"trace"`) || !strings.Contains(string(got), `"responseBody":"secret prompt"`) {
		t.Fatalf("expected combined trace and request detail, calls=%d data=%s", requests, got)
	}
}

func TestPoolDashboardTraceDeniesBodyWithoutGrantAndRejectsMultipleAccounts(t *testing.T) {
	called := false
	account := Account{Credentials: map[string]any{"base_url": "https://vm.token5.vip", "api_key": "sk-vm-pool-secret"}}
	withoutBody := newPoolDashboardTestService(poolDashboardGrantStub{allow: true}, []Account{account}, nil, func(*http.Request) (*http.Response, error) {
		called = true
		return poolDashboardResponse(http.StatusOK, `{"ok":true,"data":{}}`), nil
	})
	if _, err := withoutBody.Trace(context.Background(), 8, 3, "request-id", true); err != ErrPoolDashboardBodyDenied || called {
		t.Fatalf("body access should be rejected before upstream call, err=%v called=%v", err, called)
	}

	multiple := newPoolDashboardTestService(poolDashboardGrantStub{allow: true}, []Account{account, account}, nil, nil)
	if _, err := multiple.Usage(context.Background(), 8, 3, false); err != ErrPoolDashboardNoAccount {
		t.Fatalf("expected single-account invariant error, got %v", err)
	}

	denied := newPoolDashboardTestService(poolDashboardGrantStub{}, []Account{account}, nil, nil)
	if _, err := denied.Usage(context.Background(), 8, 3, false); err != ErrPoolDashboardDenied {
		t.Fatalf("expected grant check to deny usage, got %v", err)
	}
}

func TestPoolDashboardGrantSaveRequiresSingleConfiguredToken5Account(t *testing.T) {
	calls := 0
	grants := poolDashboardGrantStub{replaces: &calls}
	account := Account{Credentials: map[string]any{"base_url": "https://example.com", "api_key": "sk-vm-pool-secret"}}
	svc := NewPoolDashboardService(grants, poolDashboardAccountStub{accounts: []Account{account}}, poolDashboardGroupStub{}, nil)
	if err := svc.ReplaceGrants(context.Background(), 3, []int64{8}, nil); err != ErrPoolDashboardAccountConfig || calls != 0 {
		t.Fatalf("expected unsafe account config to block grants, err=%v calls=%d", err, calls)
	}

	account.Credentials["base_url"] = "https://vm.token5.vip"
	svc = NewPoolDashboardService(grants, poolDashboardAccountStub{accounts: []Account{account}}, poolDashboardGroupStub{}, nil)
	if err := svc.ReplaceGrants(context.Background(), 3, []int64{8}, []int64{8}); err != nil || calls != 1 {
		t.Fatalf("expected valid account config to permit grants, err=%v calls=%d", err, calls)
	}
	if err := svc.ReplaceGrants(context.Background(), 3, []int64{8}, []int64{9}); err != ErrPoolDashboardBadGrant || calls != 1 {
		t.Fatalf("body grant must be a subset of read grants, err=%v calls=%d", err, calls)
	}
}
