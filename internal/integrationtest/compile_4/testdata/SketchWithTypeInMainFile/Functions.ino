void setup() {
  setMode(enabled ? ON : OFF);
}

void loop() {}

bool readEnabled() {
  return true;
}

void setMode(Mode mode) {
  (void)mode;
}
