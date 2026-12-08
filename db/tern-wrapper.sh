#!/bin/bash
set -e

CMD=$1
CONFIG="tern.conf"
MIGRATIONS="migrations"

case "$CMD" in
  up)
    echo "Applying all pending migrations..."
    tern migrate -c $CONFIG --migrations $MIGRATIONS
    ;;
    
  status)
    echo "Checking migration status..."
    tern status -c $CONFIG --migrations $MIGRATIONS
    ;;
    
  down1)
    echo "Attempting to rollback 1 version..."
    
    # Capture status output
    STATUS_OUTPUT=$(tern status -c $CONFIG --migrations $MIGRATIONS)
    # Extract the last line that starts with "  +" (applied migration)
    # Example format assumptions:
    #   +  1  init
    #   +  2  update
    CURRENT_VERSION=$(echo "$STATUS_OUTPUT" | grep -E "^\s+\+\s+[0-9]+" | tail -n 1 | awk '{print $2}')
    
    if [ -z "$CURRENT_VERSION" ]; then
      echo "No applied migrations found (Current Version: 0)."
      echo "Nothing to rollback."
      exit 1
    fi
    
    echo "Current Version: $CURRENT_VERSION"
    
    # Get all available versions from file system (001_name.sql -> 1)
    # We assume standard naming: NNN_name.sql
    available_versions=$(ls $MIGRATIONS | grep -E "^[0-9]+_" | awk -F_ '{print $1 + 0}' | sort -n)
    
    prev_version=0
    target_version=""
    
    # Iterate to find the version immediately preceding CURRENT_VERSION
    for ver in $available_versions; do
      if [ "$ver" -eq "$CURRENT_VERSION" ]; then
        target_version=$prev_version
        break
      fi
      prev_version=$ver
    done
    
    if [ -z "$target_version" ]; then
        # If we didn't find current version in the list (weird state), default to 0?
        # Or maybe current version IS the first one, so loop break didn't trigger 'prev_version' assignment correctly if logic is flawed?
        # Actually logic above: prev_version starts at 0. If first loop item is current, target becomes 0. Correct.
        echo "Could not determining target version. Is the current version ($CURRENT_VERSION) in the migrations folder?"
        exit 1
    fi
    
    echo "Rolling back to Version: $target_version"
    tern migrate -c $CONFIG --migrations $MIGRATIONS -d $target_version
    ;;
    
  *)
    echo "Usage: $0 {up|status|down1}"
    exit 1
    ;;
esac
