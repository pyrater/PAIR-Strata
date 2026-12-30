// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntentManualOff(t *testing.T) {
	e := waitingModelExecutor(t)
	ctx := t.Context()
	auto := startOpts{Automatic: true}
	require.NoError(t, e.Start(ctx, "fake"))
	require.NoError(t, e.stopIntent("fake", true))
	require.NoError(t, e.StartWith(ctx, "fake", auto))
	require.NoError(t, e.stopIntent("fake", true))
	require.NoError(t, e.Stop("fake"))
	require.NoError(t, e.stopIntent("fake", true))
	fresh := NewExecutor(e.reg, NewReporter(nil), func(string, any) {}, e.baseDir)
	t.Cleanup(fresh.StopAll)
	require.NoError(t, fresh.RestoreEnabled(ctx))
	require.ErrorIs(t, fresh.StartWith(ctx, "fake", auto), errManualOff)
	st, err := fresh.Status("fake")
	require.NoError(t, err)
	require.True(t, st.ManualOff)
	require.False(t, st.Enabled)
	require.NoError(t, fresh.Start(ctx, "fake"))
	st, err = fresh.Status("fake")
	require.NoError(t, err)
	require.False(t, st.ManualOff)
	require.True(t, st.Enabled)
}
func TestIntentUnitOwnership(t *testing.T) {
	prefix := "0::/user.slice/user-1000.slice/user@1000.service/app.slice/"
	require.True(t, ownsUnit(prefix+poppyUnit+"\n", 1000))
	for _, v := range []string{prefix + "other.service", prefix + "bad-" + poppyUnit, prefix + poppyUnit + ".other", "0::/system.slice/" + poppyUnit} {
		require.False(t, ownsUnit(v, 1000))
	}
	require.False(t, ownsUnit(prefix+poppyUnit, 1001))
}
func TestIntentPoppyLifecycle(t *testing.T) {
	for _, initial := range []string{"enabled", "disabled", "static"} {
		t.Run(initial, func(t *testing.T) {
			dir := t.TempDir()
			s := newDesiredStateStore(dir)
			ctx := t.Context()
			mode := initial
			running := true
			run := func(_ context.Context, op string) (string, error) {
				switch op {
				case "show":
					return mode, nil
				case "stop":
					running = false
				case "start":
					running = true
				case "enable":
					mode = "enabled"
				case "disable":
					mode = "disabled"
				default:
					t.Fatal(op)
				}
				return "", nil
			}
			require.NoError(t, s.changeUnit(ctx, false, true, run))
			require.False(t, running)
			require.Equal(t, initial, mode)
			require.NoError(t, s.changeUnit(ctx, true, true, run))
			require.True(t, running)
			require.NoError(t, s.intent("strata", false, false))
			require.NoError(t, s.changeUnit(ctx, false, false, run))
			require.False(t, running)
			require.NotEqual(t, "enabled", mode)
			s = newDesiredStateStore(dir)
			require.ErrorIs(t, s.changeUnit(ctx, true, true, run), errManualOff)
			require.False(t, running)
			require.NoError(t, s.changeUnit(ctx, true, false, run))
			require.True(t, running)
			require.Equal(t, initial, mode)
		})
	}
}
func TestIntentServiceFailure(t *testing.T) {
	s := newDesiredStateStore(t.TempDir())
	err := s.changeUnit(t.Context(), false, false, func(_ context.Context, op string) (string, error) {
		if op == "show" {
			return "enabled", nil
		}
		return "", errors.New("unit unavailable")
	})
	require.ErrorContains(t, err, "unit unavailable")
	v, err := s.readIntent()
	require.NoError(t, err)
	require.True(t, v.RestoreBoot)
}

func TestIntentRemoteStopBeatsRestore(t *testing.T) {
	e := waitingModelExecutor(t)
	server := controlServer{exec: e}
	send := func(start bool) EngineStatus {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", controlStopPath, strings.NewReader(`{"engine":"fake"}`))
		if start {
			req.URL.Path = controlStartPath
			server.handleStart(rec, req)
		} else {
			server.handleStop(rec, req)
		}
		require.Equal(t, 200, rec.Code, rec.Body.String())
		var out EngineStatus
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	require.True(t, send(true).Enabled)
	require.True(t, send(false).ManualOff)
	require.ErrorIs(t, e.StartWith(t.Context(), "fake", startOpts{Automatic: true}), errManualOff)
	require.False(t, send(true).ManualOff)
}
