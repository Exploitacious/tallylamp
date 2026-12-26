# hear, the recognizer of internal/recognize, on whisper.cpp. The Dockerfile builds it; by hand:
#   cmake -S hear -B build -DWHISPER_SOURCE_DIR=/path/to/whisper.cpp && cmake --build build --target hear
cmake_minimum_required(VERSION 3.16)
project(hear C CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
if(NOT CMAKE_BUILD_TYPE)
  set(CMAKE_BUILD_TYPE Release)
endif()

set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)
set(WHISPER_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(WHISPER_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(WHISPER_BUILD_SERVER OFF CACHE BOOL "" FORCE)
# Not for the machine that builds it: for any processor of the kind that hear.cpp asks for.
set(GGML_NATIVE OFF CACHE BOOL "" FORCE)
set(GGML_OPENMP OFF CACHE BOOL "" FORCE)
if(CMAKE_SYSTEM_PROCESSOR MATCHES "x86_64|AMD64")
  foreach(has SSE42 AVX AVX2 FMA F16C BMI2)
    set(GGML_${has} ON CACHE BOOL "" FORCE)
  endforeach()
endif()

add_subdirectory(${WHISPER_SOURCE_DIR} whisper EXCLUDE_FROM_ALL)

add_executable(hear hear.cpp)
target_link_libraries(hear PRIVATE whisper)
target_link_options(hear PRIVATE -static-libstdc++ -static-libgcc)
