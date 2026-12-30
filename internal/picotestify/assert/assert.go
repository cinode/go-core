/*
Copyright © 2025 Bartłomiej Święcki (byo)

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package assert

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"cmp"
)

// TestingT is a subset of testify's assert.TestingT (Errorf) extended with
// Helper (optional in testify), so that any TestingT implementation works
// with both picotestify and testify.
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}

func fail(t TestingT, msgAndArgs []any, fmtString string, fmtArgs ...any) {
	// Same formatting as testing.T.Error (fmt.Sprintln without the trailing newline)
	msg := fmt.Sprintln(append([]any{fmt.Sprintf(fmtString, fmtArgs...)}, msgAndArgs...)...)
	t.Errorf("%s", strings.TrimSuffix(msg, "\n"))
}

func Equal[T any](t TestingT, expected, actual T, msgAndArgs ...any) bool {
	t.Helper()

	if reflect.DeepEqual(expected, actual) {
		return true
	}

	fail(t, msgAndArgs, "Values not equal, expected: %+v, actual: %+v", expected, actual)

	return false
}

func NotEqual[T any](t TestingT, expected, actual T, msgAndArgs ...any) bool {
	t.Helper()

	if !reflect.DeepEqual(expected, actual) {
		return true
	}

	fail(t, msgAndArgs, "Values are equal: %v", actual)

	return false
}

func True(t TestingT, condition bool, msgAndArgs ...any) bool {
	t.Helper()

	if condition {
		return true
	}

	fail(t, msgAndArgs, "Condition is not true")

	return false
}

func False(t TestingT, condition bool, msgAndArgs ...any) bool {
	t.Helper()

	if !condition {
		return true
	}

	fail(t, msgAndArgs, "Condition is not false")

	return false
}

func Nil(t TestingT, object any, msgAndArgs ...any) bool {
	t.Helper()

	if isNil(object) {
		return true
	}

	fail(t, msgAndArgs, "Object is not nil")

	return false
}

func NotNil(t TestingT, object any, msgAndArgs ...any) bool {
	t.Helper()

	if !isNil(object) {
		return true
	}

	fail(t, msgAndArgs, "Object is nil")

	return false
}

func isNil(object any) bool {
	if object == nil {
		return true
	}

	value := reflect.ValueOf(object)
	switch value.Kind() {
	case
		reflect.Chan,
		reflect.Func,
		reflect.Interface,
		reflect.Map,
		reflect.Pointer,
		reflect.Slice,
		reflect.UnsafePointer:
		if value.IsNil() {
			return true
		}
	}

	return false
}

func NoError(t TestingT, err error, msgAndArgs ...any) bool {
	t.Helper()

	if err == nil {
		return true
	}

	fail(t, msgAndArgs, "Received unexpected error: %v", err)

	return false
}

func Error(t TestingT, err error, msgAndArgs ...any) bool {
	t.Helper()

	if err != nil {
		return true
	}

	fail(t, msgAndArgs, "An error is expected but got nil.")

	return false
}

func ErrorIs(t TestingT, err, target error, msgAndArgs ...any) bool {
	t.Helper()

	if errors.Is(err, target) {
		return true
	}

	fail(t, msgAndArgs, "Error is not %T: %v", target, err)

	return false
}

func ErrorContains(t TestingT, err error, contains string, msgAndArgs ...any) bool {
	t.Helper()

	if err != nil && strings.Contains(err.Error(), contains) {
		return true
	}

	if err == nil {
		fail(t, msgAndArgs, "Expected error containing %q but got nil", contains)
	} else {
		fail(t, msgAndArgs, "Error %q does not contain %q", err.Error(), contains)
	}

	return false
}

func Empty(t TestingT, object any, msgAndArgs ...any) bool {
	t.Helper()

	if isEmpty(object) {
		return true
	}

	fail(t, msgAndArgs, "Object is not empty")

	return false
}

func NotEmpty(t TestingT, object any, msgAndArgs ...any) bool {
	t.Helper()

	if !isEmpty(object) {
		return true
	}

	fail(t, msgAndArgs, "Object is empty")

	return false
}

func isEmpty(object any) bool {
	if object == nil {
		return true
	}

	value := reflect.ValueOf(object)
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	}

	return false
}

func Greater[T cmp.Ordered](t TestingT, a, b T, msgAndArgs ...any) bool {
	t.Helper()

	if a > b {
		return true
	}

	fail(t, msgAndArgs, "Expected %v to be greater than %v", a, b)

	return false
}

func GreaterOrEqual[T cmp.Ordered](t TestingT, a, b T, msgAndArgs ...any) bool {
	t.Helper()

	if a >= b {
		return true
	}

	fail(t, msgAndArgs, "Expected %v to be greater or equal than %v", a, b)

	return false
}

func isZero(value any) bool {
	return value == nil || reflect.DeepEqual(value, reflect.Zero(reflect.TypeOf(value)).Interface())
}

func Zero(t TestingT, value any, msgAndArgs ...any) bool {
	t.Helper()

	if isZero(value) {
		return true
	}

	fail(t, msgAndArgs, "Expected %v to be zero", value)

	return false
}

func NotZero(t TestingT, value any, msgAndArgs ...any) bool {
	t.Helper()

	if !isZero(value) {
		return true
	}

	fail(t, msgAndArgs, "Expected %v to not be zero", value)

	return false
}

func didPanic(f func()) (didPanic bool) {
	didPanic = true

	defer func() { _ = recover() }()

	f()
	didPanic = false

	return
}

func Panics(t TestingT, f func(), msgAndArgs ...any) bool {
	t.Helper()

	if didPanic(f) {
		return true
	}

	fail(t, msgAndArgs, "Expected function to panic")

	return false
}

func NotPanics(t TestingT, f func(), msgAndArgs ...any) bool {
	t.Helper()

	if !didPanic(f) {
		return true
	}

	fail(t, msgAndArgs, "Expected function not to panic")

	return false
}

func Regexp(t TestingT, pattern, text string, msgAndArgs ...any) bool {
	t.Helper()

	if matches, err := regexp.MatchString(pattern, text); err != nil {
		fail(t, msgAndArgs, "Invalid regexp pattern: %v", err)

		return false
	} else if matches {
		return true
	}

	fail(t, msgAndArgs, "Expected %v to match %v", text, pattern)

	return false
}

func Len(t TestingT, obj any, length int, msgAndArgs ...any) bool {
	t.Helper()

	r := reflect.ValueOf(obj)

	if r.Len() == length {
		return true
	}

	fail(t, msgAndArgs, "Expected length of %d, found: %d", length, r.Len())

	return false
}
