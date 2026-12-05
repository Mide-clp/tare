# Tare checks. make copy-lint: the plain-words check over what readers see (platform v0.16).
COPY_LINT_PATHS = web/src core/internal
include platform/copy-lint.mk
