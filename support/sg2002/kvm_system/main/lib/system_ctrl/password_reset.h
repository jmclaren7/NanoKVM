#ifndef PASSWORD_RESET_H_
#define PASSWORD_RESET_H_

// What the reset button does to the credentials of the device. Independent of
// MaixCDK, so that this file pair also compiles on a host.

// "xxxx-xxxx-xxxx-xxxx", without the terminator
#define RESET_PASSWORD_LENGTH 19

typedef struct {
	const char* shadow = "/etc/shadow";
	const char* account = "/etc/kvm/pwd";	// AccountFile in server/authn/store.go
	const char* ssh_off = "/etc/init.d/S50sshd permanent_off";
	unsigned settle_ms = 1000;
} reset_target_t;

typedef struct {
	bool web_login;	// In the state that the function's name says
	bool root_and_ssh;	// Root password replaced and SSH off
} reset_result_t;

// Make a random password that can be read off a small screen. Its 16 random
// characters hold 67 bits.
bool generate_reset_password(char (&password)[RESET_PASSWORD_LENGTH + 1]);

// Both turn SSH off, replace the root password and remove every web account. A
// step that fails does not stop the others, because the owner has to get back in.
// A power cut leaves each file as it was or as it should be, never in between.

// The password becomes that of the web account "admin" and of root.
reset_result_t reset_to_password(const char* password, const reset_target_t& target = reset_target_t());

// The server creates its default account, which has to change its password at the
// first login. Until then no password opens the root account.
reset_result_t reset_to_default_login(const reset_target_t& target = reset_target_t());

#endif // PASSWORD_RESET_H_
