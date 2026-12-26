package authn

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/serversupervisor/server/internal/auth"
	"github.com/serversupervisor/server/internal/models"
)

func TestVerifySecondFactor(t *testing.T) {
	secret, _, codes, err := auth.GenerateTOTPSecret("alice")
	if err != nil {
		t.Fatal(err)
	}
	hashed, err := auth.HashBackupCodes(codes)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	enrolled := models.User{ID: 1, Username: "alice", MFAEnabled: true, TOTPSecret: secret, BackupCodes: hashed}
	pending := enrolled
	pending.MFAEnabled = false

	for name, tc := range map[string]struct {
		user  models.User
		code  string
		fails int
		want  int
	}{
		"TOTP code":                        {enrolled, valid, 0, 0},
		"backup code":                      {enrolled, codes[0], 0, 0},
		"wrong code":                       {enrolled, "000000", 0, 400},
		"empty code":                       {enrolled, "", 0, 400},
		"factor registered but not in use": {pending, valid, 0, 400},
		"address blocked":                  {enrolled, valid, bruteForceMaxFails, 429},
	} {
		user := tc.user
		svc := newSvc(&fakeRepo{user: &user, failCount: tc.fails})
		err := svc.VerifySecondFactor(context.Background(), "alice", tc.code, "1.2.3.4", "")
		if tc.want == 0 && err != nil || tc.want != 0 && httpStatus(err) != tc.want {
			t.Errorf("%s: %v, want status %d", name, err, tc.want)
		}
	}
}
