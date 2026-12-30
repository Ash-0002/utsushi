package lambdahttp

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func event(method, path, query, body string) events.LambdaFunctionURLRequest {
	ev := events.LambdaFunctionURLRequest{RawPath: path, RawQueryString: query, Body: body,
		Headers: map[string]string{"content-type": "application/json"}}
	ev.RequestContext.DomainName = "abc.lambda-url.ap-south-1.on.aws"
	ev.RequestContext.HTTP.Method = method
	ev.RequestContext.HTTP.SourceIP = "203.0.113.7"
	return ev
}

func TestRequestReachesTheHandlerWhole(t *testing.T) {
	ev := event("POST", "/api/v1/orders/a%2Fb", "q=1&q=2", base64.StdEncoding.EncodeToString([]byte{0xff, 0x00}))
	ev.IsBase64Encoded = true
	ev.Cookies = []string{"a=1", "b=2"}

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) != "\xff\x00" {
			t.Errorf("body = %q", body)
		}
		if r.URL.EscapedPath() != "/api/v1/orders/a%2Fb" || len(r.URL.Query()["q"]) != 2 {
			t.Errorf("url = %s", r.URL)
		}
		if c, err := r.Cookie("b"); err != nil || c.Value != "2" {
			t.Errorf("cookie b: %v %v", c, err)
		}
		if r.RemoteAddr != "203.0.113.7:0" || r.Host != "abc.lambda-url.ap-south-1.on.aws" {
			t.Errorf("remote %q host %q", r.RemoteAddr, r.Host)
		}
		w.WriteHeader(http.StatusCreated)
	})
	res, err := Wrap(h, nil)(context.Background(), ev)
	if err != nil || res.StatusCode != http.StatusCreated {
		t.Fatalf("got %d, %v", res.StatusCode, err)
	}
}

func TestBothLoginCookiesSurvive(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "access", Value: "1"})
		http.SetCookie(w, &http.Cookie{Name: "refresh", Value: "2"})
		_, _ = w.Write([]byte("₹800"))
	})
	res, _ := Wrap(h, nil)(context.Background(), event("GET", "/", "", ""))
	if len(res.Cookies) != 2 {
		t.Fatalf("cookies = %v", res.Cookies)
	}
	if _, ok := res.Headers["Set-Cookie"]; ok {
		t.Error("Set-Cookie must not also be a header")
	}
	if res.Body != "₹800" || res.IsBase64Encoded {
		t.Errorf("body %q base64 %v", res.Body, res.IsBase64Encoded)
	}
}

func TestAfterRunsBeforeTheReply(t *testing.T) {
	ran := false
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	_, _ = Wrap(h, func() { ran = true })(context.Background(), event("GET", "/", "", ""))
	if !ran {
		t.Error("after did not run")
	}
}

func TestBrokenBodyIsRefused(t *testing.T) {
	ev := event("POST", "/", "", "not base64!")
	ev.IsBase64Encoded = true
	res, err := Wrap(http.NotFoundHandler(), nil)(context.Background(), ev)
	if err != nil || res.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, %v", res.StatusCode, err)
	}
}
