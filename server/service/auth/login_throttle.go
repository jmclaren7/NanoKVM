package auth

import (
	"math"
	"net/netip"
	"sync"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"

	log "github.com/sirupsen/logrus"
)

const (
	// Records kept per table. A full table drops its oldest record.
	maxLoginRecords = 1024

	// How long a caller is told to wait when the answer depends on attempts
	// that are still being checked.
	loginRetryDelay = time.Second

	// The longest an account stays closed after a failure. Anyone can cause
	// this by failing to log in, so it has to stay short.
	maxAccountDelay = 30 * time.Second
)

var logins = newLoginThrottle()

// loginThrottle limits password guessing in two ways:
//
//   - A source that fails too often in a row is locked out for the configured
//     time.
//   - An account that fails too often, wherever the attempts come from, accepts
//     one attempt at a time with a growing delay in between. This bounds a
//     guesser that has many addresses.
//
// An attempt occupies its place from begin until it is settled, so parallel
// attempts cannot outrun the count of failures.
type loginThrottle struct {
	mutex    sync.Mutex
	now      func() time.Time
	sources  map[string]*loginRecord
	accounts map[string]*loginRecord
}

type loginRecord struct {
	failures     int
	pending      int // attempts that have begun and are not settled
	lastFailed   time.Time
	blockedUntil time.Time
}

type loginLimits struct {
	maxFailures int
	lockout     time.Duration // not positive: no limit
}

// loginAttempt is an attempt that was let through. Exactly one of its methods
// takes effect: the first one called.
type loginAttempt struct {
	throttle *loginThrottle
	limits   loginLimits
	settled  bool

	source, account             string
	sourceRecord, accountRecord *loginRecord
}

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{
		now:      time.Now,
		sources:  make(map[string]*loginRecord),
		accounts: make(map[string]*loginRecord),
	}
}

func currentLoginLimits() loginLimits {
	security := config.GetInstance().Security
	// Capped so that a very large value cannot overflow and turn the limit off.
	lockout := min(security.LoginLockoutDuration, math.MaxInt32)
	return loginLimits{
		maxFailures: security.LoginMaxFailures,
		lockout:     time.Duration(lockout) * time.Second,
	}
}

// begin lets an attempt through or returns how long to wait before the next
// one. An empty account applies the limit of the source only.
func (t *loginThrottle) begin(source, account string, limits loginLimits) (*loginAttempt, time.Duration) {
	attempt := &loginAttempt{throttle: t, limits: limits, source: source, account: account}
	if limits.lockout <= 0 {
		attempt.settled = true
		return attempt, 0
	}

	t.mutex.Lock()
	defer t.mutex.Unlock()
	now := t.now()

	if record := t.sources[source]; record != nil {
		if wait := record.blockedUntil.Sub(now); wait > 0 {
			return nil, wait
		}
		if now.Sub(record.lastFailed) > limits.lockout {
			record.failures = 0
		}
		if record.failures+record.pending >= limits.maxFailures {
			return nil, loginRetryDelay
		}
	}
	if record := t.accounts[account]; record != nil && account != "" {
		if wait := record.blockedUntil.Sub(now); wait > 0 {
			return nil, wait
		}
		failures := record.recentFailures(now, limits)
		if record.pending > 0 && failures+record.pending >= limits.freeAccountFailures() {
			return nil, loginRetryDelay
		}
	}

	attempt.sourceRecord = openLoginRecord(t.sources, source)
	if attempt.sourceRecord == nil {
		return nil, loginRetryDelay
	}
	if account != "" {
		attempt.accountRecord = openLoginRecord(t.accounts, account)
		if attempt.accountRecord == nil {
			closeLoginRecord(t.sources, source, attempt.sourceRecord, now)
			return nil, loginRetryDelay
		}
	}
	return attempt, 0
}

// forget drops all failures and lockouts. Attempts in progress stay counted.
func (t *loginThrottle) forget() {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	for _, records := range []map[string]*loginRecord{t.sources, t.accounts} {
		for key, record := range records {
			record.failures, record.blockedUntil = 0, time.Time{}
			if record.pending == 0 {
				delete(records, key)
			}
		}
	}
}

// succeed forgets the failures of the source. Those of the account stay: they
// can be someone else's, and must not start over whenever the owner logs in.
func (a *loginAttempt) succeed() {
	a.settle(func(time.Time) { a.sourceRecord.failures = 0 })
}

// cancel ends an attempt whose password was not checked. It does nothing to an
// attempt that is already settled.
func (a *loginAttempt) cancel() {
	a.settle(func(time.Time) {})
}

func (a *loginAttempt) fail() {
	a.settle(func(now time.Time) {
		source := a.sourceRecord
		source.failures++
		source.lastFailed = now
		if source.failures >= a.limits.maxFailures {
			source.failures = 0
			source.blockedUntil = now.Add(a.limits.lockout)
			log.Warnf("too many failed logins from %s, locked out for %s", a.source, a.limits.lockout)
		}

		if account := a.accountRecord; account != nil {
			// Failures past the longest delay would only make the account take
			// longer to recover.
			account.failures = account.recentFailures(now, a.limits)
			if a.limits.accountDelay(account.failures) < a.limits.longestAccountDelay() {
				account.failures++
			}
			account.lastFailed = now
			account.blockedUntil = now.Add(a.limits.accountDelay(account.failures))
		}
	})
}

func (a *loginAttempt) settle(record func(now time.Time)) {
	if a.settled {
		return
	}
	a.settled = true

	a.throttle.mutex.Lock()
	defer a.throttle.mutex.Unlock()
	now := a.throttle.now()
	record(now)
	closeLoginRecord(a.throttle.sources, a.source, a.sourceRecord, now)
	if a.accountRecord != nil {
		closeLoginRecord(a.throttle.accounts, a.account, a.accountRecord, now)
	}
}

// recentFailures is the number of failures that still count against an account.
// One is forgotten each time the longest delay passes without another failure.
func (r *loginRecord) recentFailures(now time.Time, limits loginLimits) int {
	if r.failures == 0 {
		return 0
	}
	forgotten := now.Sub(r.lastFailed) / limits.longestAccountDelay()
	return max(0, r.failures-int(min(forgotten, time.Duration(r.failures))))
}

// freeAccountFailures is above the limit of a source, so that one source alone
// is locked out before it slows down the account for everyone.
func (l loginLimits) freeAccountFailures() int {
	return 2 * l.maxFailures
}

func (l loginLimits) longestAccountDelay() time.Duration {
	return min(maxAccountDelay, l.lockout)
}

// accountDelay grows from one second to the longest delay.
func (l loginLimits) accountDelay(failures int) time.Duration {
	delay, longest := time.Second, l.longestAccountDelay()
	if failures < l.freeAccountFailures() {
		return 0
	}
	for range failures - l.freeAccountFailures() {
		if delay >= longest {
			break
		}
		delay *= 2
	}
	return min(delay, longest)
}

// openLoginRecord returns the record of a new attempt, or nil if the table is
// full of attempts that are not settled.
func openLoginRecord(records map[string]*loginRecord, key string) *loginRecord {
	record := records[key]
	if record == nil {
		if len(records) >= maxLoginRecords && !dropOldestLoginRecord(records) {
			return nil
		}
		record = &loginRecord{}
		records[key] = record
	}
	record.pending++
	return record
}

func closeLoginRecord(records map[string]*loginRecord, key string, record *loginRecord, now time.Time) {
	record.pending--
	if record.pending == 0 && record.failures == 0 && !record.blockedUntil.After(now) {
		delete(records, key)
	}
}

func dropOldestLoginRecord(records map[string]*loginRecord) bool {
	oldest, found := "", false
	for key, record := range records {
		if record.pending == 0 && (!found || record.lastFailed.Before(records[oldest].lastFailed)) {
			oldest, found = key, true
		}
	}
	if found {
		delete(records, oldest)
	}
	return found
}

// loginSource names the client that a peer address belongs to. An IPv6 client
// usually has a whole /64 to pick addresses from, so the /64 counts as one.
//
// The address must be the one of the TCP connection. A forwarding header would
// let a client choose its own.
func loginSource(remoteIP string) string {
	address, err := netip.ParseAddr(remoteIP)
	if err != nil {
		return "an unknown address"
	}
	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}
	prefix, err := address.Prefix(64)
	if err != nil {
		return address.String()
	}
	return prefix.String()
}

// loginAccount names the account that an attempt counts against. It does not
// depend on whether the account exists, which the answers must not reveal. A
// name that no account can have is left out: it needs no protection.
func loginAccount(username string) string {
	if authn.ValidateUsername(username) != nil {
		return ""
	}
	return username
}
