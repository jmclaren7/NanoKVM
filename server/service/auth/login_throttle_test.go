package auth

import (
	"fmt"
	"testing"
	"time"

	"NanoKVM-Server/config"
)

var testLimits = loginLimits{maxFailures: 5, lockout: 5 * time.Minute}

type fakeClock struct{ time time.Time }

func (c *fakeClock) advance(duration time.Duration) { c.time = c.time.Add(duration) }

func newTestThrottle() (*loginThrottle, *fakeClock) {
	clock := &fakeClock{time.Unix(1_800_000_000, 0)}
	throttle := newLoginThrottle()
	throttle.now = func() time.Time { return clock.time }
	return throttle, clock
}

func mustBegin(t *testing.T, throttle *loginThrottle, source, account string) *loginAttempt {
	t.Helper()
	attempt, wait := throttle.begin(source, account, testLimits)
	if attempt == nil {
		t.Fatalf("attempt from %q for %q refused for %s", source, account, wait)
	}
	return attempt
}

func mustRefuse(t *testing.T, throttle *loginThrottle, source, account string, want time.Duration) {
	t.Helper()
	attempt, wait := throttle.begin(source, account, testLimits)
	if attempt != nil {
		t.Fatalf("attempt from %q for %q was let through", source, account)
	}
	if wait != want {
		t.Fatalf("wait = %s, want %s", wait, want)
	}
}

func TestSourceIsLockedOutForAWhile(t *testing.T) {
	throttle, clock := newTestThrottle()
	for range testLimits.maxFailures {
		mustBegin(t, throttle, "a", "admin").fail()
	}
	mustRefuse(t, throttle, "a", "admin", testLimits.lockout)
	mustRefuse(t, throttle, "a", "other", testLimits.lockout)
	mustBegin(t, throttle, "b", "admin").succeed()

	clock.advance(testLimits.lockout - time.Second)
	mustRefuse(t, throttle, "a", "admin", time.Second)
	clock.advance(time.Second)
	for range testLimits.maxFailures {
		mustBegin(t, throttle, "a", "admin").fail()
	}
	mustRefuse(t, throttle, "a", "admin", testLimits.lockout)
}

func TestSuccessAndTimeClearTheFailuresOfASource(t *testing.T) {
	throttle, clock := newTestThrottle()
	fail := func(count int) {
		for range count {
			mustBegin(t, throttle, "a", "").fail()
		}
	}
	fail(testLimits.maxFailures - 1)
	mustBegin(t, throttle, "a", "").succeed()
	fail(testLimits.maxFailures - 1)
	clock.advance(testLimits.lockout + time.Second)
	fail(testLimits.maxFailures - 1)
	mustBegin(t, throttle, "a", "")
}

func TestParallelAttemptsCountBeforeTheyFail(t *testing.T) {
	throttle, _ := newTestThrottle()
	attempts := make([]*loginAttempt, 0, testLimits.maxFailures)
	for range testLimits.maxFailures {
		attempts = append(attempts, mustBegin(t, throttle, "a", "admin"))
	}
	mustRefuse(t, throttle, "a", "admin", loginRetryDelay)

	attempts[0].cancel()
	attempts[0] = mustBegin(t, throttle, "a", "admin")
	for _, attempt := range attempts {
		attempt.fail()
		attempt.fail() // only the first call counts
		attempt.cancel()
	}
	mustRefuse(t, throttle, "a", "admin", testLimits.lockout)
}

// Whoever has many addresses gets a few quick guesses at an account and then
// one per 30 seconds. The owner never has to wait longer than that.
func TestManySourcesSlowDownOneAccount(t *testing.T) {
	throttle, clock := newTestThrottle()
	guesses := 0
	guess := func() {
		guesses++
		mustBegin(t, throttle, fmt.Sprintf("source %d", guesses), "admin").fail()
	}
	for range testLimits.freeAccountFailures() {
		guess()
	}
	for _, seconds := range []time.Duration{1, 2, 4, 8, 16, 30, 30, 30} {
		mustRefuse(t, throttle, "owner", "admin", seconds*time.Second)
		mustBegin(t, throttle, "owner", "other").cancel()
		clock.advance(seconds * time.Second)
		guess()
	}

	clock.advance(maxAccountDelay)
	attempt := mustBegin(t, throttle, "one", "admin")
	mustRefuse(t, throttle, "two", "admin", loginRetryDelay)
	attempt.succeed()

	// The failures of others must not follow the owner around once they stop.
	clock.advance(10 * time.Minute)
	for range testLimits.maxFailures {
		mustBegin(t, throttle, "owner", "admin").fail()
	}
	mustBegin(t, throttle, "second address of the owner", "admin")
}

func TestOneSourceCannotCloseAnAccount(t *testing.T) {
	throttle, clock := newTestThrottle()
	for range 3600 {
		if attempt, _ := throttle.begin("attacker", "admin", testLimits); attempt != nil {
			attempt.fail()
		}
		mustBegin(t, throttle, "owner", "admin").cancel()
		clock.advance(time.Second)
	}
}

func TestLoginRecordsAreBounded(t *testing.T) {
	throttle, clock := newTestThrottle()
	waiting := mustBegin(t, throttle, "waiting", "waiting")
	for range testLimits.maxFailures {
		mustBegin(t, throttle, "oldest", "oldest").fail()
	}
	clock.advance(time.Second)
	for range testLimits.maxFailures {
		mustBegin(t, throttle, "newer", "newer").fail()
	}
	for index := range maxLoginRecords - 2 {
		clock.advance(time.Millisecond)
		key := fmt.Sprintf("filler%d", index)
		mustBegin(t, throttle, key, key).fail()
	}
	if len(throttle.sources) != maxLoginRecords || len(throttle.accounts) != maxLoginRecords {
		t.Fatalf("%d sources and %d accounts, want %d", len(throttle.sources), len(throttle.accounts), maxLoginRecords)
	}
	if throttle.sources["oldest"] != nil || throttle.accounts["oldest"] != nil {
		t.Fatal("the oldest record was kept")
	}
	if throttle.sources["newer"] == nil || throttle.sources["waiting"] == nil {
		t.Fatal("a newer or unsettled record was dropped")
	}
	waiting.cancel()
	if throttle.sources["waiting"] != nil || throttle.accounts["waiting"] != nil {
		t.Fatal("an attempt that was not checked left a record")
	}
}

func TestATableFullOfUnsettledAttemptsTakesNoMore(t *testing.T) {
	throttle, _ := newTestThrottle()
	for index := range maxLoginRecords {
		mustBegin(t, throttle, fmt.Sprintf("source %d", index), "")
	}
	mustRefuse(t, throttle, "one more", "", loginRetryDelay)
	if len(throttle.sources) != maxLoginRecords {
		t.Fatalf("%d sources, want %d", len(throttle.sources), maxLoginRecords)
	}
}

func TestNegativeLockoutTurnsTheLimitOff(t *testing.T) {
	security := &config.GetInstance().Security
	original := *security
	defer func() { *security = original }()

	*security = config.Security{LoginLockoutDuration: -1, LoginMaxFailures: 5}
	throttle, _ := newTestThrottle()
	for range 100 {
		attempt, wait := throttle.begin("a", "admin", currentLoginLimits())
		if attempt == nil {
			t.Fatalf("refused for %s", wait)
		}
		attempt.fail()
	}

	security.LoginLockoutDuration = 9_999_999_999
	if lockout := currentLoginLimits().lockout; lockout <= 0 {
		t.Fatalf("a very long lockout became %s", lockout)
	}
}

func TestLoginSource(t *testing.T) {
	for address, want := range map[string]string{
		"192.0.2.7":               "192.0.2.7",
		"::ffff:192.0.2.7":        "192.0.2.7",
		"2001:db8:1:2:3:4:5:6":    "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1":    "2001:db8:1:2::/64",
		"2001:db8:1:3::1":         "2001:db8:1:3::/64",
		"fe80::1%eth0":            "fe80::/64",
		"::1":                     "::/64",
		"":                        "an unknown address",
		"192.0.2.7, 198.51.100.1": "an unknown address",
	} {
		if got := loginSource(address); got != want {
			t.Errorf("loginSource(%q) = %q, want %q", address, got, want)
		}
	}
}
