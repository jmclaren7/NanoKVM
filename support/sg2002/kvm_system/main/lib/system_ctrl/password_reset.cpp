#include "password_reset.h"

#include <crypt.h>
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/random.h>
#include <sys/stat.h>
#include <unistd.h>

#include <chrono>
#include <string>
#include <thread>

// Lowercase letters and digits that stay apart in the 6x8 font of the OLED. Those
// left out are easily taken for one of these or for each other.
static const char password_alphabet[] = "cdfhjkmprtwxy234679";
static const char salt_alphabet[] = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz";

static bool random_text(char* text, size_t length, const char* alphabet)
{
	const size_t symbols = strlen(alphabet);
	// Values from here on would make the first symbols more likely
	const size_t limit = 256 - 256 % symbols;
	while(length > 0){
		unsigned char value;
		if(getrandom(&value, sizeof(value), 0) != sizeof(value)){
			if(errno == EINTR) continue;
			return false;
		}
		if(value >= limit) continue;
		*text++ = alphabet[value % symbols];
		length--;
	}
	return true;
}

bool generate_reset_password(char (&password)[RESET_PASSWORD_LENGTH + 1])
{
	if(!random_text(password, RESET_PASSWORD_LENGTH, password_alphabet)) return false;
	for(int i = 4; i < RESET_PASSWORD_LENGTH; i += 5) password[i] = '-';
	password[RESET_PASSWORD_LENGTH] = '\0';
	return true;
}

// Hash with a crypt(3) method, given as the prefix of its setting.
static bool hash_password(const char* password, const char* method, size_t salt_length, std::string& hash)
{
	char salt[32] = {};
	if(salt_length >= sizeof(salt) || !random_text(salt, salt_length, salt_alphabet)) return false;
	const std::string setting = std::string(method) + salt;
	const char* result = crypt(password, setting.c_str());
	// A method the C library lacks gives NULL or a short marker instead of a hash
	if(result == NULL || strncmp(result, method, strlen(method)) != 0 ||
	   strlen(result) <= setting.length()) return false;
	hash = result;
	return true;
}

static void sync_directory_of(const std::string& path)
{
	const int fd = open(path.substr(0, path.rfind('/') + 1).c_str(), O_RDONLY | O_DIRECTORY | O_CLOEXEC);
	if(fd < 0) return;
	fsync(fd);
	close(fd);
}

// Replace a file in one step: a power cut leaves the old or the new content.
static bool replace_file(const std::string& path, const std::string& content, mode_t mode)
{
	const std::string temporary = path + ".reset";
	unlink(temporary.c_str());
	const int fd = open(temporary.c_str(), O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0600);
	if(fd < 0) return false;
	bool written = write(fd, content.data(), content.length()) == (ssize_t)content.length() &&
		fchmod(fd, mode) == 0 && fsync(fd) == 0;
	if(close(fd) != 0) written = false;
	if(!written || rename(temporary.c_str(), path.c_str()) != 0){
		unlink(temporary.c_str());
		return false;
	}
	sync_directory_of(path);
	return true;
}

static bool remove_file(const std::string& path)
{
	if(unlink(path.c_str()) != 0 && errno != ENOENT) return false;
	sync_directory_of(path);
	return true;
}

// The image has no chpasswd, and the passwd it has stores an MD5 hash and does
// not sync, so the entry is replaced here.
static bool set_root_hash(const std::string& path, const std::string& hash)
{
	const int fd = open(path.c_str(), O_RDONLY | O_CLOEXEC);
	if(fd < 0) return false;
	struct stat info;
	std::string content;
	char chunk[1024];
	ssize_t length = fstat(fd, &info) == 0 ? 1 : -1;
	while(length > 0){
		length = read(fd, chunk, sizeof(chunk));
		if(length > 0) content.append(chunk, length);
	}
	close(fd);
	if(length < 0) return false;	// Never write back a part of the file

	static const char name[] = "root:";
	size_t line = 0;
	while(content.compare(line, strlen(name), name) != 0){
		line = content.find('\n', line);
		if(line == std::string::npos) return false;
		line++;
	}
	const size_t begin = line + strlen(name);
	const size_t end = content.find_first_of(":\n", begin);
	if(end == std::string::npos) return false;
	content.replace(begin, end - begin, hash);
	return replace_file(path, content, info.st_mode & 07777);
}

// Not system(), which makes this process ignore the SIGINT that stops it.
static bool run(const char* command)
{
	FILE* fp = popen(command, "w");
	return fp != NULL && pclose(fp) == 0;
}

// An empty account removes the file, for the server to create its default.
static reset_result_t apply_credentials(const reset_target_t& target, const std::string& root_hash, const std::string& account)
{
	// First, so that no step below is ever reachable over SSH
	const bool ssh_off = run(target.ssh_off);
	if(!ssh_off) printf("[kvms]password reset: SSH was not turned off\n");

	// Twice, because the server may be about to save a change it began before the
	// first pass, which would bring the old accounts or the old MCP key back.
	bool mcp = false;
	bool root = false;
	bool web = false;
	for(int pass = 0; pass < 2; pass++){
		if(pass > 0) std::this_thread::sleep_for(std::chrono::milliseconds(target.settle_ms));
		// The server looks at both files on every MCP request. A missing mode is off,
		// and it makes a new key when MCP is turned on without one.
		const bool no_key = remove_file(target.mcp_key);
		mcp = remove_file(target.mcp_mode) && no_key;
		if(!mcp) printf("[kvms]password reset: MCP access not removed\n");
		root = set_root_hash(target.shadow, root_hash);
		if(!root) printf("[kvms]password reset: root password not changed\n");
		web = account.empty() ? remove_file(target.account) : replace_file(target.account, account, 0600);
		if(!web) printf("[kvms]password reset: web account not changed\n");
	}
	return {web, root && ssh_off && mcp};
}

reset_result_t reset_to_password(const char* password, const reset_target_t& target)
{
	std::string root_hash;
	std::string web_hash;
	if(!hash_password(password, "$6$", 16, root_hash) ||
	   !hash_password(password, "$2a$10$", 22, web_hash)) return {false, false};

	// The single-account format, which the server still reads and converts at the
	// first login. server/authn/device_reset_test.go holds it to that.
	return apply_credentials(target, root_hash,
		"{\"username\":\"admin\",\"password\":\"" + web_hash + "\"}\n");
}

reset_result_t reset_to_default_login(const reset_target_t& target)
{
	return apply_credentials(target, "*", "");
}
