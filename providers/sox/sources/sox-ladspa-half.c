/* A LADSPA plugin that halves its input. The structure follows ladspa.h 1.1. */
typedef float D; typedef void *H; typedef struct { int hint; float lo, hi; } R;
typedef struct Desc { unsigned long id; const char *label; int props; const char *name, *maker, *copy; unsigned long n;
  const int *ports; const char *const *names; const R *hints; void *impl;
  H (*inst)(const struct Desc *, unsigned long); void (*conn)(H, unsigned long, D *); void (*act)(H);
  void (*run)(H, unsigned long); void (*radd)(H, unsigned long); void (*gain)(H, D); void (*deact)(H); void (*clean)(H); } Desc;
static D *port[2];
static H inst(const Desc *d, unsigned long r) { return port; }
static void conn(H h, unsigned long i, D *p) { port[i] = p; }
static void run(H h, unsigned long n) { for (unsigned long i = 0; i < n; i++) port[1][i] = port[0][i] * 0.5f; }
static void clean(H h) {}
static const int ports[2] = {1 | 8, 2 | 8};
static const char *const names[2] = {"in", "out"};
static const R hints[2];
static const Desc desc = {1, "half", 0, "Half", "test", "None", 2, ports, names, hints, 0, inst, conn, 0, run, 0, 0, 0, clean};
const Desc *ladspa_descriptor(unsigned long i) { return i ? 0 : &desc; }
