package ytmusic

import (
	"context"
	"net/url"
	"testing"
)

type fakeTVSolver struct {
	playerID  string
	rawSig    string
	rawN      string
	solvedSig string
	solvedN   string
}

func (f *fakeTVSolver) TVSignatureTimestamp(context.Context, string) (int, error) {
	return 0, nil
}

func (f *fakeTVSolver) SolveTVSignature(_ context.Context, s, playerID string) (string, error) {
	f.rawSig = s
	f.playerID = playerID
	return f.solvedSig, nil
}

func (f *fakeTVSolver) SolveTVN(_ context.Context, n, playerID string) (string, error) {
	f.rawN = n
	f.playerID = playerID
	return f.solvedN, nil
}

func TestTVFormatURLPreservesQueryOrderAndSignatureEncoding(t *testing.T) {
	inner := "https://rr.example/videoplayback?expire=1&n=rawN&mime=audio%2Fmp4&z=last"
	cipher := url.Values{
		"url": {inner},
		"s":   {"rawSig"},
		"sp":  {"signature"},
	}.Encode()
	solver := &fakeTVSolver{solvedSig: "solvedSig==", solvedN: "solvedN"}

	got, err := (&Client{}).tvFormatURL(t.Context(),
		solver, map[string]any{"signatureCipher": cipher}, "abcdef12")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://rr.example/videoplayback?expire=1&n=solvedN&mime=audio%2Fmp4&z=last&signature=solvedSig%3D%3D"
	if got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
	if solver.rawSig != "rawSig" || solver.rawN != "rawN" || solver.playerID != "abcdef12" {
		t.Fatalf("solver inputs: sig=%q n=%q player=%q", solver.rawSig, solver.rawN, solver.playerID)
	}
}

func TestReplaceRawQueryValuePreservesOrder(t *testing.T) {
	got, err := replaceRawQueryValue("a=1&n=old&sig=x%3D%3D&b=2", "n", "new+n")
	if err != nil {
		t.Fatal(err)
	}
	want := "a=1&n=new%2Bn&sig=x%3D%3D&b=2"
	if got != want {
		t.Fatalf("query = %q, want %q", got, want)
	}
}
