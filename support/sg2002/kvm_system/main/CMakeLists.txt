
list(APPEND ADD_INCLUDE 
                        "include"
                        "lib/libqr"
                        "lib/system_ctrl"
                        "lib/system_state"
                        "lib/system_init"
                        "lib/oled_ctrl"
                        "lib/oled_ui"
                        )

list(APPEND ADD_PRIVATE_INCLUDE "../../additional/kvm/include")

append_srcs_dir(ADD_SRCS    
                        "src"
                        "lib/libqr"
                        "lib/system_ctrl"
                        "lib/system_state"
                        "lib/system_init"
                        "lib/oled_ctrl"
                        "lib/oled_ui"
                        )       # append source file in src dir to var ADD_SRCS

list(APPEND ADD_REQUIREMENTS basic peripheral)

# Abort when a stack buffer is overrun. The check links, because the C library
# has to provide the canary. _FORTIFY_SOURCE is left out: musl ignores it.
include(CheckCXXSourceCompiles)
set(CMAKE_REQUIRED_FLAGS "-fstack-protector-strong")
check_cxx_source_compiles("
#include <stdio.h>
int main() { char text[16]; return fgets(text, sizeof(text), stdin) ? text[0] : 0; }
" HAVE_STACK_PROTECTOR_STRONG)
unset(CMAKE_REQUIRED_FLAGS)
if(HAVE_STACK_PROTECTOR_STRONG)
    list(APPEND ADD_DEFINITIONS_PRIVATE -fstack-protector-strong)
endif()

register_component()
