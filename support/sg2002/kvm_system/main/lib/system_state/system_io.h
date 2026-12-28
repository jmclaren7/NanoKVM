#ifndef SYSTEM_IO_H_
#define SYSTEM_IO_H_

#include <stddef.h>

// Bounded input and command execution. Independent of MaixCDK, so that this
// file pair also compiles on a host.

// Read the start of a file into buf, which is always NUL-terminated. Returns the
// length, which is 0 if the file is missing, unreadable or empty.
size_t read_text_file(const char* path, char* buf, size_t size);

// Read the first line that a shell command prints, on the same terms. The
// command must be a constant: text from a file or the network goes to
// run_command() instead.
size_t read_command_line(const char* command, char* buf, size_t size);

// Reduce text to its first word, dropping any whitespace around it.
void keep_first_word(char* text);

// True for a literal IPv4 or IPv6 address and nothing else.
bool is_ip_address(const char* text);

// Run argv[0], searched in PATH, without a shell and with its standard output
// discarded. argv ends with NULL. Returns the exit status, or -1 if the command
// could not be run, was killed by a signal or did not finish in time.
int run_command(const char* const argv[], int timeout_ms);

#endif // SYSTEM_IO_H_
