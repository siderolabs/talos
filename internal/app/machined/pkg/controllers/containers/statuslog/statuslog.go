// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package statuslog logs the transitions of the aggregated status of a container.
package statuslog

import (
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

// Log reports a change in the aggregated state, health or error of one container.
func Log(logger *zap.Logger, containerSpecID string, before, after containers.ContainerStatusSpec) {
	if before.State != after.State {
		fields := []zap.Field{
			zap.String("container", containerSpecID),
			zap.Stringer("from", before.State),
			zap.Stringer("to", after.State),
			zap.Stringer("health", after.Health),
		}

		if len(after.WaitingFor) > 0 {
			fields = append(fields, zap.Strings("waitingFor", after.WaitingFor))
		}

		if after.PID != 0 {
			fields = append(fields, zap.Uint32("pid", after.PID))
		}

		fields = appendErrorFields(fields, after)

		logger.Info("container state changed", fields...)

		return
	}

	// Within one state, health only moves on the outcome of a health check.
	if before.Health != after.Health {
		fields := []zap.Field{
			zap.String("container", containerSpecID),
			zap.Stringer("state", after.State),
			zap.Stringer("from", before.Health),
			zap.Stringer("to", after.Health),
		}

		fields = appendErrorFields(fields, after)

		// Log degradation at warn, so it (and its error) shows up when filtering for warnings.
		if after.Health == containers.ContainerHealthDegraded {
			logger.Warn("container health changed", fields...)
		} else {
			logger.Info("container health changed", fields...)
		}

		return
	}

	// A container that stays in the same state but picks up a new error has still made news.
	if after.Error != "" && (before.Error != after.Error || before.ErrorLastLog != after.ErrorLastLog) {
		fields := []zap.Field{
			zap.String("container", containerSpecID),
			zap.Stringer("state", after.State),
		}

		fields = appendErrorFields(fields, after)

		logger.Warn("container reported an error", fields...)
	}
}

// appendErrorFields appends the log fields for a container's error and last log, if set.
func appendErrorFields(fields []zap.Field, status containers.ContainerStatusSpec) []zap.Field {
	if status.Error == "" {
		return fields
	}

	fields = append(fields, zap.String("error", status.Error))

	if status.ErrorLastLog != "" {
		fields = append(fields, zap.String("lastLog", status.ErrorLastLog))
	}

	return fields
}
