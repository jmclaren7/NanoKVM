#include "system_io.h"

#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <signal.h>
#include <spawn.h>
#include <stdio.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

#include <chrono>

size_t read_text_file(const char* path, char* buf, size_t size)
{
	size_t length = 0;
	// "e": commands started by another thread must not inherit the descriptor.
	FILE* fp = fopen(path, "re");
	if(fp != NULL){
		length = fread(buf, 1, size - 1, fp);
		fclose(fp);
	}
	buf[length] = '\0';
	return length;
}

size_t read_command_line(const char* command, char* buf, size_t size)
{
	buf[0] = '\0';
	FILE* fp = popen(command, "re");
	if(fp != NULL){
		if(fgets(buf, size, fp) == NULL) buf[0] = '\0';
		pclose(fp);
	}
	return strlen(buf);
}

void keep_first_word(char* text)
{
	static const char blank[] = " \t\r\n";
	char* word = text + strspn(text, blank);
	word[strcspn(word, blank)] = '\0';
	memmove(text, word, strlen(word) + 1);
}

bool is_ip_address(const char* text)
{
	struct in6_addr addr;	// Large enough for both families
	return inet_pton(AF_INET, text, &addr) == 1 || inet_pton(AF_INET6, text, &addr) == 1;
}

int run_command(const char* const argv[], int timeout_ms)
{
	// posix_spawn rather than fork: only the calling thread waits, and nothing
	// runs in a copy of this multithreaded process.
	posix_spawn_file_actions_t actions;
	if(posix_spawn_file_actions_init(&actions) != 0) return -1;
	pid_t pid = -1;
	int error = posix_spawn_file_actions_addopen(&actions, STDOUT_FILENO, "/dev/null", O_WRONLY, 0);
	if(error == 0) error = posix_spawnp(&pid, argv[0], &actions, NULL, (char* const*)argv, environ);
	posix_spawn_file_actions_destroy(&actions);
	if(error != 0) return -1;

	const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
	int status = 0;
	pid_t done;
	while((done = waitpid(pid, &status, WNOHANG)) == 0 || (done < 0 && errno == EINTR)){
		if(std::chrono::steady_clock::now() >= deadline){
			// The child has not been reaped, so pid cannot have been reused.
			kill(pid, SIGKILL);
			while(waitpid(pid, &status, 0) < 0 && errno == EINTR);
			return -1;
		}
		usleep(20 * 1000);
	}
	return (done == pid && WIFEXITED(status)) ? WEXITSTATUS(status) : -1;
}
