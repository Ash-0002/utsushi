package db

import "testing"

// The string Neon's dashboard hands out, which is what gets pasted.
const neonString = "postgresql://owner:secret@ep-quiet-sun-123456.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require"

func TestPastedNeonStringDoesNotSendChannelBindingToPostgres(t *testing.T) {
	cfg, err := parseConfig(neonString)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := cfg.ConnConfig.RuntimeParams["channel_binding"]; ok {
		t.Errorf("channel_binding=%q would be sent to the server as a setting, which it rejects", v)
	}
}

func TestParseConfigKeepsTheRealSettings(t *testing.T) {
	cfg, err := parseConfig(neonString)
	if err != nil {
		t.Fatal(err)
	}
	cc := cfg.ConnConfig
	if cc.Host != "ep-quiet-sun-123456.ap-southeast-1.aws.neon.tech" || cc.Database != "neondb" || cc.User != "owner" {
		t.Errorf("lost part of the connection: host=%q db=%q user=%q", cc.Host, cc.Database, cc.User)
	}
	if cc.TLSConfig == nil {
		t.Error("sslmode=require was lost: the link would be unencrypted")
	}
}

func TestBadStringIsAnError(t *testing.T) {
	if _, err := parseConfig("not a url ::"); err == nil {
		t.Error("garbage parsed without error")
	}
}
