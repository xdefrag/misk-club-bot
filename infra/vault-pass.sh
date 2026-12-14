#!/usr/bin/env bash
# Prints the ansible-vault password from the macOS Keychain.
# The password itself never lives in the repository.
set -euo pipefail
security find-generic-password -s misk-ansible-vault -a xdefrag -w
