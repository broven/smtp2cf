package server

import "testing"

func runLogin(t *testing.T, seq [][]byte, expectUser, expectPass string) (string, string, bool) {
	t.Helper()
	var gotUser, gotPass string
	verified := false
	srv := newLoginServer(func(u, p string) error {
		gotUser, gotPass = u, p
		verified = true
		return nil
	})
	for i, r := range seq {
		_, done, err := srv.Next(r)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if done {
			break
		}
	}
	return gotUser, gotPass, verified
}

func TestLogin_ChallengeResponse(t *testing.T) {
	u, p, ok := runLogin(t, [][]byte{nil, []byte("alice"), []byte("secret")}, "alice", "secret")
	if !ok || u != "alice" || p != "secret" {
		t.Fatalf("got user=%q pass=%q ok=%v", u, p, ok)
	}
}

func TestLogin_InitialResponseUsername(t *testing.T) {
	// Client sends username as initial response (Python smtplib does this).
	u, p, ok := runLogin(t, [][]byte{[]byte("alice"), []byte("secret")}, "alice", "secret")
	if !ok || u != "alice" || p != "secret" {
		t.Fatalf("got user=%q pass=%q ok=%v", u, p, ok)
	}
}
