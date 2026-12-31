// SPDX-FileCopyrightText: Copyright 2021 The Things Industries B.V.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"

	packetbroker "github.com/packetbroker/go-api/v3"
)

func TestNetworkInitConfigPath(t *testing.T) {
	t.Parallel()

	path, err := networkInitConfigPath("", nil)
	if err != nil || path != ".pb.yaml" {
		t.Fatalf("default path = %q, err = %v", path, err)
	}

	const custom = "./pb.yaml"
	for _, readErr := range []error{nil, fmt.Errorf("read config file: %w", os.ErrNotExist)} {
		path, err := networkInitConfigPath(custom, readErr)
		if err != nil || path != custom {
			t.Fatalf("explicit path with read error %v = %q, err = %v", readErr, path, err)
		}
	}

	malformed := errors.New("invalid YAML")
	if _, err := networkInitConfigPath(custom, malformed); !errors.Is(err, malformed) {
		t.Fatalf("expected the configuration read error, got %v", err)
	}
}

func TestMergeDevAddrBlocks(t *testing.T) {
	t.Parallel()

	equals := func(x, y *packetbroker.DevAddrBlock) bool {
		return x.GetPrefix().GetValue() == y.GetPrefix().GetValue() &&
			x.GetPrefix().GetLength() == y.GetPrefix().GetLength() &&
			x.GetHomeNetworkClusterId() == y.GetHomeNetworkClusterId()
	}

	for i, set := range []struct {
		current,
		add,
		remove []*packetbroker.DevAddrBlock
	}{
		{
			current: []*packetbroker.DevAddrBlock{
				{
					Prefix: &packetbroker.DevAddrPrefix{
						Value:  0x26000000,
						Length: 24,
					},
					HomeNetworkClusterId: "test-1",
				},
				{
					Prefix: &packetbroker.DevAddrPrefix{
						Value:  0x27123400,
						Length: 24,
					},
					HomeNetworkClusterId: "test-2",
				},
			},
			add: []*packetbroker.DevAddrBlock{
				{
					Prefix: &packetbroker.DevAddrPrefix{
						Value:  0x27123400,
						Length: 24,
					},
					HomeNetworkClusterId: "test-2-updated",
				},
				{
					Prefix: &packetbroker.DevAddrPrefix{
						Value:  0x27432100,
						Length: 24,
					},
					HomeNetworkClusterId: "test-3",
				},
			},
			remove: []*packetbroker.DevAddrBlock{
				{
					Prefix: &packetbroker.DevAddrPrefix{
						Value:  0x26000000,
						Length: 24,
					},
				},
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()

			res := mergeDevAddrBlocks(set.current, set.add, set.remove)
			if len(res) != 2 {
				t.Fatalf("unexpected length %d (expected %d)", len(res), 2)
			}
			if !equals(res[0], &packetbroker.DevAddrBlock{
				Prefix: &packetbroker.DevAddrPrefix{
					Value:  0x27123400,
					Length: 24,
				},
				HomeNetworkClusterId: "test-2-updated",
			}) {
				t.Fatalf("unexpected block at position 0: %s at %s", res[0].GetPrefix(), res[0].GetHomeNetworkClusterId())
			}
			if !equals(res[1], &packetbroker.DevAddrBlock{
				Prefix: &packetbroker.DevAddrPrefix{
					Value:  0x27432100,
					Length: 24,
				},
				HomeNetworkClusterId: "test-3",
			}) {
				t.Fatalf("unexpected block at position 1: %s at %s", res[1].GetPrefix(), res[1].GetHomeNetworkClusterId())
			}
		})
	}
}
