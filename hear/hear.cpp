// hear says which language is spoken. It reads 16 kHz mono signed 16-bit sound on stdin and writes
// a line such as "en 0.9300" for every language with any likelihood, the likeliest first. Sound with
// nothing in it gets no line.
//
//   hear MODEL [THREADS] < sound
//   hear -check MODEL        whether this machine can hear at all
//
// internal/recognize goes by the exit codes.
#include "whisper.h"

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <vector>

namespace {

enum { kUsage = 2, kTooLittle = 3, kModel = 4, kFailed = 5, kCannot = 6 };

const size_t kRate = 16000;
const size_t kMost = kRate * 30; // what the model takes at once
const size_t kLeast = kRate * 5;
const int kQuiet = 64; // of 32767: below this there is nothing to hear

void silent(enum ggml_log_level, const char *, void *) {}

// The library is built for processors with AVX2. This file is not, so that it can ask first.
bool able() {
#if defined(__x86_64__)
  __builtin_cpu_init();
  return __builtin_cpu_supports("avx2") && __builtin_cpu_supports("fma") && __builtin_cpu_supports("f16c") && __builtin_cpu_supports("bmi2");
#else
  return true;
#endif
}

whisper_context *load(const char *path) {
  whisper_log_set(silent, nullptr);
  whisper_context_params p = whisper_context_default_params();
  p.use_gpu = false;
  return whisper_init_from_file_with_params(path, p);
}

} // namespace

int main(int argc, char **argv) {
  const bool check = argc == 3 && strcmp(argv[1], "-check") == 0;
  if (!check && (argc < 2 || argc > 3 || argv[1][0] == '-')) {
    fprintf(stderr, "usage: hear MODEL [THREADS] < sound, or hear -check MODEL\n");
    return kUsage;
  }
  if (!able()) {
    fprintf(stderr, "hear: this processor lacks AVX2\n");
    return kCannot;
  }
  if (check) {
    whisper_context *c = load(argv[2]);
    if (!c) {
      fprintf(stderr, "hear: the model could not be read\n");
      return kModel;
    }
    whisper_free(c);
    return 0;
  }
  const int threads = argc > 2 ? std::min(16, std::max(1, atoi(argv[2]))) : 2;

  std::vector<float> pcm;
  pcm.reserve(kMost);
  int16_t block[4096];
  int loudest = 0;
  for (size_t n; pcm.size() < kMost && (n = fread(block, sizeof block[0], 4096, stdin)) > 0;) {
    for (size_t i = 0; i < n && pcm.size() < kMost; i++) {
      loudest = std::max(loudest, abs(static_cast<int>(block[i])));
      pcm.push_back(block[i] / 32768.0f);
    }
  }
  if (pcm.size() < kLeast) {
    fprintf(stderr, "hear: too little sound\n");
    return kTooLittle;
  }
  if (loudest < kQuiet) return 0;

  whisper_context *c = load(argv[1]);
  if (!c) {
    fprintf(stderr, "hear: the model could not be read\n");
    return kModel;
  }
  std::vector<float> is(whisper_lang_max_id() + 1);
  if (whisper_pcm_to_mel(c, pcm.data(), static_cast<int>(pcm.size()), threads) != 0 ||
      whisper_lang_auto_detect(c, 0, threads, is.data()) < 0) {
    fprintf(stderr, "hear: failed\n");
    whisper_free(c);
    return kFailed;
  }
  std::vector<int> order(is.size());
  for (size_t i = 0; i < order.size(); i++) order[i] = static_cast<int>(i);
  std::sort(order.begin(), order.end(), [&](int a, int b) { return is[a] > is[b]; });
  for (size_t k = 0; k < order.size(); k++) {
    const float p = is[order[k]];
    if (!std::isfinite(p) || (k > 0 && p < 0.001f)) break;
    printf("%s %.4f\n", whisper_lang_str(order[k]), p);
  }
  whisper_free(c);
  return 0;
}
