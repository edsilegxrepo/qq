#!/bin/bash

set -eo pipefail

# Select platform binary (avoids picking an ELF bin/qq on Windows when both exist)
case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN*) QQ_BIN="bin/qq.exe" ;;
  *) QQ_BIN="bin/qq" ;;
esac

# Global counters
total_tests=0
passed_tests=0
skipped_tests=0
failed_tests=0

# Cleanup function
cli_tmp_dir=""

cleanup() {
  if [[ -n "$cli_tmp_dir" ]]; then
    rm -rf "$cli_tmp_dir"
  fi
  if [[ $failed_tests -gt 0 ]]; then
    print "red" "Tests failed! $failed_tests failures out of $total_tests tests"
    exit 1
  fi
}
trap cleanup EXIT

# Validation function
validate_prerequisites() {
  local missing_deps=()

  if ! command -v jq &> /dev/null; then
    missing_deps+=("jq")
  fi

  if [[ ! -f "$QQ_BIN" ]]; then
    print "red" "Error: $QQ_BIN not found. Run 'make build' first."
    exit 1
  fi

  if [[ ! -d "tests" ]]; then
    print "red" "Error: tests directory not found"
    exit 1
  fi

  if [[ ${#missing_deps[@]} -gt 0 ]]; then
    print "red" "Error: Missing dependencies: ${missing_deps[*]}"
    print "red" "Please install the missing dependencies and try again."
    exit 1
  fi
}

# Enhanced print function
print() {
  local color="$1"
  local message="$2"
  case $color in
    red)
      echo -e "\033[0;31m$message\033[0m" >&2
      ;;
    green)
      echo -e "\033[0;32m$message\033[0m"
      ;;
    yellow)
      echo -e "\033[0;33m$message\033[0m"
      ;;
    blue)
      echo -e "\033[0;34m$message\033[0m"
      ;;
    *)
      echo "$message"
      ;;
  esac
}

# Skip logic function
should_skip_conversion() {
  local input="$1"
  local output="$2"
  local reason=""

  # CSV and TSV are tabular formats; only interoperable with each other
  if [[ "$input" == "csv" && "$output" != "csv" && "$output" != "tsv" ]]; then
    reason="CSV to non-tabular conversion not supported"
  elif [[ "$input" == "tsv" && "$output" != "tsv" && "$output" != "csv" ]]; then
    reason="TSV to non-tabular conversion not supported"
  elif [[ "$output" == "csv" && "$input" != "csv" && "$input" != "tsv" ]]; then
    reason="Non-tabular to CSV conversion not supported"
  elif [[ "$output" == "tsv" && "$input" != "tsv" && "$input" != "csv" ]]; then
    reason="Non-tabular to TSV conversion not supported"
  # Parquet is only interoperable with itself
  elif [[ "$output" == "parquet" && "$input" != "parquet" ]]; then
    reason="Non-parquet to parquet conversion not supported"
  elif [[ "$input" == "parquet" && "$output" != "parquet" ]]; then
    reason="Parquet to non-parquet conversion not supported"
  # Avro output requires array-of-records input (tabular sources already caught above)
  elif [[ "$output" == "avro" && "$input" != "avro" && "$input" != "cbor" && "$input" != "msgpack" ]]; then
    reason="Non-tabular to avro conversion not supported"
  # These test fixtures produce top-level arrays; TOML and INI require a top-level map
  elif [[ ("$input" == "cbor" || "$input" == "avro" || "$input" == "jsonl") && ("$output" == "toml" || "$output" == "ini") ]]; then
    reason="Array-valued $input cannot be marshaled to $output (requires top-level map)"
  # Properties marshal requires a flat map[string]string; only env and properties satisfy that
  elif [[ "$output" == "properties" && "$input" != "properties" && "$input" != "env" ]]; then
    reason="Only flat string k/v formats can be marshaled to properties"
  # env output only supports flat key-value structures
  elif [[ "$input" == "proto" && "$output" == "env" ]]; then
    reason="Proto to env conversion not supported (nested structures)"
  elif [[ "$output" == "env" && "$input" != "env" ]]; then
    reason="Complex structures to env conversion not supported"
  fi

  if [[ -n "$reason" ]]; then
    echo "$reason"
    return 0
  fi
  return 1
}

# Test execution wrapper
run_test() {
  local test_name="$1"
  local command="$2"

  total_tests=$((total_tests + 1))
  print "blue" "[$total_tests] Testing: $test_name"

  local exit_code=0
  eval "$command" &> /dev/null || exit_code=$?

  if [[ $exit_code -eq 0 ]]; then
    passed_tests=$((passed_tests + 1))
    print "green" "  ✓ PASS"
  else
    failed_tests=$((failed_tests + 1))
    print "red" "  ✗ FAIL: $command"
    print "red" "    Command failed with exit code $exit_code"
  fi
}

# Test gojq functionality
test_gojq_functionality() {
  print "yellow" "Testing gojq functionality..."

  # Basic queries
  run_test "identity query" \
    "echo '{\"a\":1}' | $QQ_BIN '.'"

  run_test "key access" \
    "echo '{\"name\":\"test\"}' | $QQ_BIN '.name' | grep -q 'test'"

  run_test "nested key access" \
    "echo '{\"a\":{\"b\":\"value\"}}' | $QQ_BIN '.a.b' | grep -q 'value'"

  run_test "array index" \
    "echo '[1,2,3]' | $QQ_BIN '.[1]' | grep -q '^2$'"

  run_test "array slice" \
    "echo '[1,2,3,4,5]' | $QQ_BIN '.[1:3]' | jq -e '. == [2,3]'"

  # Array operations
  run_test "array length" \
    "echo '[1,2,3]' | $QQ_BIN 'length' | grep -q '^3$'"

  run_test "map operation" \
    "echo '[1,2,3]' | $QQ_BIN 'map(. * 2)' | jq -e '. == [2,4,6]'"

  run_test "select filter" \
    "echo '[{\"a\":1},{\"a\":2},{\"a\":3}]' | $QQ_BIN '[.[] | select(.a > 1)]' | jq -e 'length == 2'"

  run_test "array iteration" \
    "echo '[1,2,3]' | $QQ_BIN '.[]' | wc -l | grep -q '3'"

  # Object operations
  run_test "keys function" \
    "echo '{\"b\":2,\"a\":1}' | $QQ_BIN 'keys' | jq -e '. == [\"a\",\"b\"]'"

  run_test "values function" \
    "echo '{\"a\":1,\"b\":2}' | $QQ_BIN '[.[] ]' | jq -e 'length == 2'"

  run_test "has function" \
    "echo '{\"a\":1}' | $QQ_BIN 'has(\"a\")' | grep -q 'true'"

  # Pipes and composition
  run_test "pipe operations" \
    "echo '[1,2,3,4,5]' | $QQ_BIN 'map(. * 2) | map(. + 1)' | jq -e '.[0] == 3'"

  run_test "multiple filters" \
    "echo '[{\"a\":1},{\"a\":2},{\"a\":3}]' | $QQ_BIN '[.[] | select(.a > 1) | .a]' | jq -e '. == [2,3]'"

  # String operations
  run_test "string concatenation" \
    "echo '{\"a\":\"hello\",\"b\":\"world\"}' | $QQ_BIN '.a + \" \" + .b' | grep -q 'hello world'"

  run_test "string split" \
    "echo '\"a,b,c\"' | $QQ_BIN 'split(\",\")' | jq -e 'length == 3'"

  # Math operations
  run_test "addition" \
    "echo '{\"a\":5,\"b\":3}' | $QQ_BIN '.a + .b' | grep -q '^8$'"

  run_test "arithmetic expression" \
    "echo '[1,2,3,4,5]' | $QQ_BIN 'map(. * 2) | add' | grep -q '^30$'"

  # Type operations
  run_test "type function" \
    "echo '42' | $QQ_BIN 'type' | grep -q 'number'"

  run_test "type check string" \
    "echo '\"test\"' | $QQ_BIN 'type' | grep -q 'string'"

  # Conditionals
  run_test "if-then-else" \
    "echo '5' | $QQ_BIN 'if . > 3 then \"big\" else \"small\" end' | grep -q 'big'"

  # Null handling
  run_test "null coalescing" \
    "echo '{\"a\":null}' | $QQ_BIN '.a // \"default\"' | grep -q 'default'"

  run_test "missing key prints null" \
    "echo '{}' | $QQ_BIN '.missing' | grep -qx 'null'"

  run_test "null literal prints null" \
    "echo '{}' | $QQ_BIN 'null' | grep -qx 'null'"

  run_test "null in yaml output" \
    "echo '{}' | $QQ_BIN '.missing' -o yaml | grep -qx 'null'"

  run_test "raw null prints null" \
    "echo '{}' | $QQ_BIN -r '.missing' | grep -qx 'null'"

  run_test "exit status on null prints null and exits 1" \
    "out=\$(echo '{}' | $QQ_BIN -e '.missing'); [[ \$? -eq 1 && \"\$out\" == 'null' ]]"

  # Sorting
  run_test "sort array" \
    "echo '[3,1,2]' | $QQ_BIN 'sort' | jq -e '. == [1,2,3]'"

  run_test "sort reverse" \
    "echo '[1,2,3]' | $QQ_BIN 'sort | reverse' | jq -e '. == [3,2,1]'"

  # Group by
  run_test "group_by operation" \
    "echo '[{\"k\":\"a\",\"v\":1},{\"k\":\"b\",\"v\":2},{\"k\":\"a\",\"v\":3}]' | $QQ_BIN 'group_by(.k) | length' | grep -q '^2$'"

  # Min/Max
  run_test "max function" \
    "echo '[1,5,3,2,4]' | $QQ_BIN 'max' | grep -q '^5$'"

  run_test "min function" \
    "echo '[1,5,3,2,4]' | $QQ_BIN 'min' | grep -q '^1$'"
}

# Test streaming functionality (jq-compatible streaming)
test_streaming_functionality() {
  print "yellow" "Testing streaming functionality..."

  # Basic streaming with simple object
  run_test "streaming simple object" \
    "echo '{\"name\":\"test\",\"id\":1}' | $QQ_BIN --stream | grep -q 'name'"

  # Streaming with array
  run_test "streaming array" \
    "echo '[1,2,3]' | $QQ_BIN --stream | grep -q '0'"

  # Streaming with filter - select only path-value pairs (length == 2)
  run_test "streaming with filter" \
    "echo '{\"a\":1,\"b\":2}' | $QQ_BIN --stream 'select(length == 2)' | grep -q '\"a\"'"

  # Streaming with nested structure
  run_test "streaming nested structure" \
    "echo '{\"user\":{\"name\":\"Bob\"}}' | $QQ_BIN --stream | grep -q 'user'"

  # Streaming from file
  local test_file="/tmp/qq_stream_test.json"
  echo '{"test":123}' > "$test_file"
  run_test "streaming from file" \
    "$QQ_BIN --stream '.' $test_file | grep -q 'test'"

  # Streaming + interactive validation (should fail)
  local exit_code=0
  echo '{}' | $QQ_BIN --stream --interactive &> /dev/null || exit_code=$?
  if [[ $exit_code -ne 0 ]]; then
    passed_tests=$((passed_tests + 1))
    total_tests=$((total_tests + 1))
    print "green" "  ✓ PASS: streaming + interactive correctly rejected"
  else
    failed_tests=$((failed_tests + 1))
    total_tests=$((total_tests + 1))
    print "red" "  ✗ FAIL: streaming + interactive should fail"
  fi

  # Cleanup
  rm -f "$test_file"
}

# Test slurp functionality
test_slurp_functionality() {
  print "yellow" "Testing slurp functionality..."

  # Slurp multiple JSON values
  run_test "slurp multiple JSON values" \
    "echo -e '{\"id\":1}\n{\"id\":2}\n{\"id\":3}' | $QQ_BIN -s 'length' | grep -q '3'"

  # Slurp with transformation
  run_test "slurp with map" \
    "echo -e '{\"id\":1}\n{\"id\":2}' | $QQ_BIN -s 'map(.id) | add' | grep -q '3'"

  # Slurp JSONL file
  local test_file="/tmp/qq_slurp_test.jsonl"
  echo -e '{"name":"Alice"}\n{"name":"Bob"}' > "$test_file"
  run_test "slurp JSONL file" \
    "$QQ_BIN -s -i jsonl 'map(.name) | join(\", \")' $test_file | grep -q 'Alice, Bob'"

  # Slurp + stream validation (should fail)
  local exit_code=0
  echo '{}' | $QQ_BIN -s --stream &> /dev/null || exit_code=$?
  if [[ $exit_code -ne 0 ]]; then
    passed_tests=$((passed_tests + 1))
    total_tests=$((total_tests + 1))
    print "green" "  ✓ PASS: slurp + stream correctly rejected"
  else
    failed_tests=$((failed_tests + 1))
    total_tests=$((total_tests + 1))
    print "red" "  ✗ FAIL: slurp + stream should fail"
  fi

  # Cleanup
  rm -f "$test_file"
}

# Test exit-status functionality
test_exit_status_functionality() {
  print "yellow" "Testing exit-status functionality..."

  # Exit status with true value (should succeed)
  local exit_code=0
  echo '{"active":true}' | $QQ_BIN -e '.active' > /dev/null 2>&1 || exit_code=$?
  if [[ $exit_code -eq 0 ]]; then
    passed_tests=$((passed_tests + 1))
    total_tests=$((total_tests + 1))
    print "green" "  ✓ PASS: exit-status returns 0 for true"
  else
    failed_tests=$((failed_tests + 1))
    total_tests=$((total_tests + 1))
    print "red" "  ✗ FAIL: exit-status should return 0 for true, got $exit_code"
  fi

  # Exit status with false value (should fail with 1)
  exit_code=0
  echo '{"active":false}' | $QQ_BIN -e '.active' > /dev/null 2>&1 || exit_code=$?
  if [[ $exit_code -eq 1 ]]; then
    passed_tests=$((passed_tests + 1))
    total_tests=$((total_tests + 1))
    print "green" "  ✓ PASS: exit-status returns 1 for false"
  else
    failed_tests=$((failed_tests + 1))
    total_tests=$((total_tests + 1))
    print "red" "  ✗ FAIL: exit-status should return 1 for false, got $exit_code"
  fi

  # Exit status with no output (should fail with 4)
  exit_code=0
  echo '5' | $QQ_BIN -e 'select(. > 10)' > /dev/null 2>&1 || exit_code=$?
  if [[ $exit_code -eq 4 ]]; then
    passed_tests=$((passed_tests + 1))
    total_tests=$((total_tests + 1))
    print "green" "  ✓ PASS: exit-status returns 4 for no output"
  else
    failed_tests=$((failed_tests + 1))
    total_tests=$((total_tests + 1))
    print "red" "  ✗ FAIL: exit-status should return 4 for no output, got $exit_code"
  fi

  # Exit status in conditional
  run_test "exit-status in conditional" \
    "echo '{\"ready\":true}' | $QQ_BIN -e '.ready' && echo 'success' | grep -q 'success'"
}

# Test CLI options: variables, null input, files, output and in-place editing
test_cli_options() {
  print "yellow" "Testing CLI options..."

  cli_tmp_dir=$(mktemp -d .cli_test.XXXXXX)
  local dir="$cli_tmp_dir"
  printf 'a: 1\nb: 1\n' > "$dir/base.yaml"
  printf 'b = 2\n' > "$dir/prod.toml"
  printf '.b + 1\n' > "$dir/prog.jq"

  run_test "null input with env" \
    "QQ_TEST_ENV=hello $QQ_BIN -n -r 'env.QQ_TEST_ENV' | grep -qx 'hello'"
  run_test "\$ENV" \
    "QQ_TEST_ENV=hello $QQ_BIN -n -r '\$ENV.QQ_TEST_ENV' | grep -qx 'hello'"
  run_test "--arg and --argjson" \
    "$QQ_BIN -n -c --arg env prod --argjson n 3 '[\$env, \$n, \$ARGS.named.env]' | grep -qx '\[\"prod\",3,\"prod\"\]'"
  run_test "--argjson rejects invalid JSON" \
    "out=\$($QQ_BIN -n --argjson n '{' .); rc=\$?; [[ \$rc -eq 1 && \$out == *'invalid JSON value'* ]]"
  run_test "--from-file" \
    "$QQ_BIN -f '$dir/prog.jq' '$dir/prod.toml' | grep -qx '3'"
  run_test "multiple files with input_filename" \
    "[[ \"\$($QQ_BIN -r 'input_filename' '$dir/base.yaml' '$dir/prod.toml')\" == \"\$(printf '%s\n%s' '$dir/base.yaml' '$dir/prod.toml')\" ]]"
  run_test "slurp merges files" \
    "$QQ_BIN -s -c '.[0] * .[1]' '$dir/base.yaml' '$dir/prod.toml' | grep -qx '{\"a\":1,\"b\":2}'"
  run_test "--indent and --compact-output" \
    "$QQ_BIN --indent 4 . '$dir/prod.toml' | grep -qx '    \"b\": 2' && $QQ_BIN -c '{x:[1]}' -n | grep -qx '{\"x\":\[1\]}'"
  run_test "yaml results are separate documents" \
    "[[ \"\$(echo '[{\"a\":1},{\"b\":2}]' | $QQ_BIN '.[]' -o yaml)\" == \"\$(printf 'a: 1\n---\nb: 2')\" ]]"
  run_test "one-item yaml list round-trips" \
    "echo '[{\"a\":1}]' | $QQ_BIN -o yaml . | $QQ_BIN -i yaml -c . | grep -qx '\[{\"a\":1}\]'"
  run_test "--completion bash" \
    "$QQ_BIN --completion bash | grep -q 'complete -o default -F __start_qq qq'"
  run_test "in-place edit" \
    "$QQ_BIN -w '.b = 5' '$dir/prod.toml' && $QQ_BIN -c . '$dir/prod.toml' | grep -qx '{\"b\":5}'"
  run_test "in-place rejects several results" \
    "out=\$($QQ_BIN -w '., .' '$dir/prod.toml'); rc=\$?; [[ \$rc -eq 1 && \$out == *'exactly one result per file'* ]] && $QQ_BIN -c . '$dir/prod.toml' | grep -qx '{\"b\":5}'"

  rm -rf "$cli_tmp_dir"
  cli_tmp_dir=""
}

# Progress summary
print_summary() {
  echo
  print "blue" "=== Test Summary ==="
  print "green" "Passed: $passed_tests"
  print "yellow" "Skipped: $skipped_tests"
  print "red" "Failed: $failed_tests"
  print "blue" "Total: $total_tests"
  echo
}

# Main execution
main() {
  print "blue" "Starting qq codec tests..."
  echo

  validate_prerequisites

  # Run gojq functionality tests
  test_gojq_functionality
  echo

  # Run streaming functionality tests
  test_streaming_functionality
  echo

  # Run slurp functionality tests
  test_slurp_functionality
  echo

  # Run exit-status functionality tests
  test_exit_status_functionality
  echo

  test_cli_options
  echo

  # Get test extensions, excluding shell scripts and ini files
  local extensions
  if ! extensions=$(find tests -maxdepth 1 -type f ! -name "*.sh" ! -name "*.ini" 2> /dev/null); then
    print "red" "Error: Failed to find test files"
    exit 1
  fi

  if [[ -z "$extensions" ]]; then
    print "yellow" "Warning: No test files found in tests/ directory"
    exit 0
  fi

  # Test all format conversions
  for input_file in $extensions; do
    local input_ext=""
    input_ext="${input_file##*.}"

    # Skip if we can't determine extension
    if [[ -z "$input_ext" || "$input_ext" == "$input_file" ]]; then
      continue
    fi

    print "yellow" "Testing conversions from $input_ext format..."

    for output_file in $extensions; do
      local output_ext=""
      output_ext="${output_file##*.}"

      # Skip if we can't determine extension
      if [[ -z "$output_ext" || "$output_ext" == "$output_file" ]]; then
        continue
      fi

      # Check if conversion should be skipped
      local skip_reason=""
      if skip_reason=$(should_skip_conversion "$input_ext" "$output_ext"); then
        skipped_tests=$((skipped_tests + 1))
        print "yellow" "  -> Skipping $input_ext->$output_ext: $skip_reason"
        continue
      fi

      # Run the conversion test
      local test_name="$input_ext -> $output_ext"
      local command
      if [[ "$input_ext" == "parquet" || "$input_ext" == "msgpack" || "$input_ext" == "cbor" || "$input_ext" == "avro" ]]; then
        # Binary formats: pass file directly to qq
        command="$QQ_BIN '.' '$input_file' -o '$output_ext'"
      else
        command="cat '$input_file' | grep -v '#' | $QQ_BIN -i '$input_ext' -o '$output_ext'"
      fi
      run_test "$test_name" "$command"
    done

    # Test embedded test cases (lines with # comments) - skip for binary files
    if [[ "$input_ext" != "parquet" && "$input_ext" != "msgpack" && "$input_ext" != "cbor" && "$input_ext" != "avro" ]] && grep -q "#" "$input_file" 2> /dev/null; then
      # Process each line with a # comment individually
      while IFS= read -r line; do
        if [[ "$line" =~ ^#[[:space:]]*(.+)$ ]]; then
          local case="${BASH_REMATCH[1]}"
          # Remove leading/trailing whitespace
          case=$(echo "$case" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
          if [[ -n "$case" ]]; then
            local test_name="$input_ext embedded case: $case"
            local command="cat '$input_file' | grep -v '^#' | $QQ_BIN -i '$input_ext' | jq $case"
            run_test "$test_name" "$command"
          fi
        fi
      done < "$input_file"
    fi
  done

  # Test jq pipeline conversions (excluding codecs with constrained structures/binary formats)
  print "yellow" "Testing jq pipeline conversions..."
  local previous_ext="json"
  for file in $extensions; do
    local current_ext
    current_ext="${file##*.}"

    if [[ "$current_ext" == "csv" || "$current_ext" == "tsv" || "$current_ext" == "parquet" || "$current_ext" == "msgpack" || "$current_ext" == "cbor" || "$current_ext" == "avro" ]]; then
      continue
    fi

    # Skip if target format doesn't support complex structures
    local skip_reason=""
    if skip_reason=$(should_skip_conversion "$current_ext" "$previous_ext"); then
      skipped_tests=$((skipped_tests + 1))
      continue
    fi

    local test_name="jq pipeline: $current_ext -> $previous_ext"
    local command="cat '$file' | grep -v '^#' | $QQ_BIN -i '$current_ext' | jq . | $QQ_BIN -o '$previous_ext'"
    run_test "$test_name" "$command"

    previous_ext="$current_ext"
  done

  print_summary

  if [[ $failed_tests -eq 0 ]]; then
    print "green" "All tests passed! 🎉"
  fi
}

main "$@"
