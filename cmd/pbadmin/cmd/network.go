// SPDX-FileCopyrightText: Copyright 2020 The Things Industries B.V.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"fmt"
	"os"

	iampb "github.com/packetbroker/go-api/iam"
	iampbv2 "github.com/packetbroker/go-api/iam/v2"
	packetbroker "github.com/packetbroker/go-api/v3"
	"github.com/packetbroker/pb/cmd/internal/column"
	"github.com/packetbroker/pb/cmd/internal/pbflag"
	"github.com/spf13/cobra"
	flag "github.com/spf13/pflag"
	"github.com/spf13/viper"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

var (
	networkCmd = &cobra.Command{
		Use:               "network",
		Aliases:           []string{"networks", "nwk", "nwks", "n"},
		Short:             "Manage Packet Broker networks",
		PersistentPreRunE: prerunConnect,
		PersistentPostRun: postrunConnect,
	}
	networkListCmd = &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List networks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			var (
				offset          = uint32(0)
				nameContains, _ = cmd.Flags().GetString("name-contains")
			)
			tabout.Println("NetID\tAuthority\tName\tDevAddr Blocks\tListed\tTarget\tDelegated NetID\t")
			for {
				res, err := iampb.NewNetworkRegistryClient(conn).ListNetworks(ctx, &iampb.ListNetworksRequest{
					Offset:       offset,
					NameContains: nameContains,
				})
				if err != nil {
					return fmt.Errorf("list networks: %w", err)
				}
				for _, t := range res.GetNetworks() {
					var delegatedNetID *uint32
					if val := t.GetDelegatedNetId(); val != nil {
						delegatedNetID = &val.Value
					}
					tabout.Printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t\n",
						packetbroker.NetID(t.GetNetId()),
						t.GetAuthority(),
						t.GetName(),
						column.DevAddrBlocks(t.GetDevAddrBlocks()),
						column.YesNo(t.GetListed()),
						(*column.Target)(t.GetTarget()),
						(*packetbroker.NetID)(delegatedNetID),
					)
				}
				offset += uint32(len(res.GetNetworks()))
				if len(res.GetNetworks()) == 0 || offset >= res.GetTotal() {
					break
				}
			}
			return nil
		},
	}
	networkCreateCmd = &cobra.Command{ //nolint:gosec // the example URL contains a placeholder password
		Use:   "create",
		Short: "Create a network",
		Example: `
  Create:
    $ pbadmin network create --net-id 000013

  Create with name and listed in the catalog:
    $ pbadmin network create --net-id 000013 --name "The Things Network" \
      --listed

  Define DevAddr blocks to named clusters:
    $ pbadmin network create --net-id 000013 \
      --dev-addr-blocks 26011000/20=eu1,26012000=eu2

  Configure a LoRaWAN Backend Interfaces 1.1 target with HTTP basic auth:
    $ pbadmin network create --net-id 000013 --target-protocol TS002_V1_1 \
      --target-address https://user:pass@example.com

  See for more target configuration options:
    $ pbadmin network update target --help`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			name, _ := cmd.Flags().GetString("name")
			devAddrBlocks, _, _ := pbflag.GetDevAddrBlocks(cmd.Flags())
			adminContact := pbflag.GetContactInfo(cmd.Flags(), "admin")
			techContact := pbflag.GetContactInfo(cmd.Flags(), "tech")
			listed, _ := cmd.Flags().GetBool("listed")
			var target *packetbroker.Target
			if err := pbflag.ApplyToTarget(cmd.Flags(), "target", &target); err != nil {
				return fmt.Errorf("configure target: %w", err)
			}
			var delegatedNetID *wrapperspb.UInt32Value
			if netID, ok := pbflag.GetNetID(cmd.Flags(), "delegated"); ok {
				delegatedNetID = wrapperspb.UInt32(uint32(netID))
			}
			res, err := iampb.NewNetworkRegistryClient(conn).CreateNetwork(ctx, &iampb.CreateNetworkRequest{
				Network: &packetbroker.Network{
					NetId:                 uint32(netID),
					Name:                  name,
					DevAddrBlocks:         devAddrBlocks,
					AdministrativeContact: adminContact,
					TechnicalContact:      techContact,
					Listed:                listed,
					Target:                target,
					DelegatedNetId:        delegatedNetID,
				},
			})
			if err != nil {
				return fmt.Errorf("create network: %w", err)
			}
			if err := column.WriteNetwork(tabout, res.GetNetwork(), false); err != nil {
				return fmt.Errorf("write network: %w", err)
			}
			return nil
		},
	}
	networkGetCmd = &cobra.Command{
		Use:   "get",
		Short: "Get a network",
		Example: `
  Get:
    $ pbadmin network get --net-id 000013`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			res, err := iampb.NewNetworkRegistryClient(conn).GetNetwork(ctx, &iampb.NetworkRequest{
				NetId: uint32(netID),
			})
			if err != nil {
				return fmt.Errorf("get network: %w", err)
			}
			verbose, _ := cmd.Flags().GetBool("verbose")
			if err := column.WriteNetwork(tabout, res.GetNetwork(), verbose); err != nil {
				return fmt.Errorf("write network: %w", err)
			}
			return nil
		},
	}
	networkUpdateCmd = &cobra.Command{
		Use:     "update",
		Aliases: []string{"up"},
		Short:   "Update a network",
		Example: `
  Update name:
    $ pbadmin network update --net-id 000013 --name "The Things Network"

  Define DevAddr blocks to named clusters:
    $ pbadmin network update --net-id 000013 \
      --dev-addr-blocks 26011000/20=eu1,26012000=eu2`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			client := iampb.NewNetworkRegistryClient(conn)
			nwk, err := client.GetNetwork(ctx, &iampb.NetworkRequest{
				NetId: uint32(netID),
			})
			if err != nil {
				return fmt.Errorf("get network: %w", err)
			}
			if cmd.Flags().Changed("listed") {
				listed, _ := cmd.Flags().GetBool("listed")
				_, err := client.UpdateNetworkListed(ctx, &iampb.UpdateNetworkListedRequest{
					NetId:  uint32(netID),
					Listed: listed,
				})
				if err != nil {
					return fmt.Errorf("update network listed: %w", err)
				}
			}
			var changed bool
			req := &iampb.UpdateNetworkRequest{
				NetId: uint32(netID),
			}
			if cmd.Flags().Changed("name") {
				name, _ := cmd.Flags().GetString("name")
				req.Name = wrapperspb.String(name)
				changed = true
			}
			devAddrBlocksAll, devAddrBlocksAllAdd, devAddrBlocksAllRemove := pbflag.GetDevAddrBlocks(cmd.Flags())
			if cmd.Flags().Changed("dev-addr-blocks") {
				req.DevAddrBlocks = &iampb.DevAddrBlocksValue{
					Value: devAddrBlocksAll,
				}
				changed = true
			} else if len(devAddrBlocksAllAdd) > 0 || len(devAddrBlocksAllRemove) > 0 {
				req.DevAddrBlocks = &iampb.DevAddrBlocksValue{
					Value: mergeDevAddrBlocks(nwk.GetNetwork().GetDevAddrBlocks(), devAddrBlocksAllAdd, devAddrBlocksAllRemove),
				}
				changed = true
			}
			if adminContact := pbflag.GetContactInfo(cmd.Flags(), "admin"); adminContact != nil {
				req.AdministrativeContact = &packetbroker.ContactInfoValue{
					Value: adminContact,
				}
				changed = true
			}
			if techContact := pbflag.GetContactInfo(cmd.Flags(), "tech"); techContact != nil {
				req.TechnicalContact = &packetbroker.ContactInfoValue{
					Value: techContact,
				}
				changed = true
			}
			if delegatedNetID, ok := pbflag.GetNetID(cmd.Flags(), "delegated"); ok {
				req.DelegatedNetId = &iampb.UpdateNetworkRequest_DelegatedNetID{
					Value: wrapperspb.UInt32(uint32(delegatedNetID)),
				}
				changed = true
			} else if unset, _ := cmd.Flags().GetBool("unset-delegated-net-id"); unset {
				req.DelegatedNetId = new(iampb.UpdateNetworkRequest_DelegatedNetID)
				changed = true
			}
			if changed {
				if _, err := client.UpdateNetwork(ctx, req); err != nil {
					return fmt.Errorf("update network: %w", err)
				}
			}
			return nil
		},
	}
	networkUpdateTargetCmd = &cobra.Command{ //nolint:gosec // the example URL contains a placeholder password
		Use:   "target",
		Short: "Update a network target",
		Example: `
  Configure a LoRaWAN Backend Interfaces 1.0 target with Packet Broker token
  authentication:
    $ pbadmin network update target --net-id 000013 \
      --protocol TS002_V1_0 --address https://example.com --pb-token

  Configure a LoRaWAN Backend Interfaces 1.0 target with HTTP basic auth:
    $ pbadmin network update target --net-id 000013 \
      --protocol TS002_V1_0 --address https://user:pass@example.com

  Configure a LoRaWAN Backend Interfaces 1.0 target with TLS:
    $ pbadmin network update target --net-id 000013 \
      --protocol TS002_V1_0 --address https://example.com \
      --root-cas-file ca.pem --tls-cert-file key.pem --tls-key-file key.pem

  Configure a LoRaWAN Backend Interfaces 1.0 target with TLS and custom
  originating NetID:
    $ pbadmin network update target --net-id 000013 --origin-net-id 000013 \
      --root-cas-file ca.pem --tls-cert-file key.pem --tls-key-file key.pem`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			client := iampb.NewNetworkRegistryClient(conn)
			nwk, err := client.GetNetwork(ctx, &iampb.NetworkRequest{
				NetId: uint32(netID),
			})
			if err != nil {
				return fmt.Errorf("get network: %w", err)
			}
			target := nwk.GetNetwork().GetTarget()
			if err := pbflag.ApplyToTarget(cmd.Flags(), "", &target); err != nil {
				return fmt.Errorf("configure target: %w", err)
			}
			req := &iampb.UpdateNetworkRequest{
				NetId: uint32(netID),
				Target: &iampb.TargetValue{
					Value: target,
				},
			}
			_, err = client.UpdateNetwork(ctx, req)
			if err != nil {
				return fmt.Errorf("update network: %w", err)
			}
			return nil
		},
	}
	networkDeleteCmd = &cobra.Command{
		Use:     "delete",
		Aliases: []string{"rm"},
		Short:   "Delete a network",
		Example: `
  Delete:
    $ pbadmin network delete --net-id 000013`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			_, err := iampb.NewNetworkRegistryClient(conn).DeleteNetwork(ctx, &iampb.NetworkRequest{
				NetId: uint32(netID),
			})
			if err != nil {
				return fmt.Errorf("delete network: %w", err)
			}
			return nil
		},
	}
	networkDeleteTargetCmd = &cobra.Command{
		Use:   "target",
		Short: "Delete a network target",
		Example: `
  Delete a network target:
    $ pbadmin network delete target --net-id 000013`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			netID, _ := pbflag.GetNetID(cmd.Flags(), "")
			client := iampb.NewNetworkRegistryClient(conn)
			req := &iampb.UpdateNetworkRequest{
				NetId: uint32(netID),
				Target: &iampb.TargetValue{
					Value: nil,
				},
			}
			_, err := client.UpdateNetwork(ctx, req)
			if err != nil {
				return fmt.Errorf("delete network target: %w", err)
			}
			return nil
		},
	}
	networkInitCmd = &cobra.Command{
		Use:   "init",
		Short: "Initialize network configuration",
		Long: `Initialize network configuration

This stores the router address and a newly requested network API key in the
file specified by --config, or in .pb.yaml in the working directory by default.
This configuration can be used by Packet Broker command-line interfaces.`,
		Example: `
  Initialize configuration for a network:
    $ pbadmin network init --net-id 000013 \
        --router-address eu.packetbroker.io

  Initialize configuration for a tenant:
    $ pbadmin network init --net-id 000013 --tenant-id ttn \
        --router-address eu.packetbroker.io

  Initialize configuration for a named cluster in a tenant:
    $ pbadmin network init --net-id 000013 --tenant-id ttn --cluster-id eu1 \
        --router-address eu.packetbroker.io

  Initialize configuration for network with rights to read networks:
    $ pbadmin network init --net-id 000013 --rights READ_NETWORK \
        --router-address eu.packetbroker.io

Rights:
  READ_NETWORK              Read networks
  READ_JOIN_SERVER          Read Join Servers
  READ_NETWORK_CONTACT      Read network contact information
  READ_ROUTING_POLICY       Read routing policies
  WRITE_ROUTING_POLICY      Write routing policies
  READ_GATEWAY_VISIBILITY   Read gateway visibilities
  WRITE_GATEWAY_VISIBILITY  Write gateway visibilities
  READ_TRAFFIC              Read traffic
  WRITE_TRAFFIC             Write traffic

Router addresses:
  apac.packetbroker.io  Asia Pacific
  eu.packetbroker.io    Europe, Middle East and Africa
  nam.packetbroker.io   Americas`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			configPath, err := networkInitConfigPath(cfgFile, cfgReadErr)
			if err != nil {
				return err
			}
			endpoint, _ := pbflag.GetEndpoint(cmd.Flags(), "")
			req := &iampbv2.CreateNetworkAPIKeyRequest{
				NetId:     uint32(endpoint.NetID),
				TenantId:  endpoint.ID,
				ClusterId: endpoint.ClusterID,
				Rights:    pbflag.GetAPIKeyRights(cmd.Flags()),
			}
			res, err := iampbv2.NewNetworkAPIKeyVaultClient(conn).CreateAPIKey(ctx, req)
			if err != nil {
				return fmt.Errorf("create API key: %w", err)
			}
			iamAddress, _ := cmd.Flags().GetString("iam-address")
			controlPlaneAddress, _ := cmd.Flags().GetString("controlplane-address")
			reportsAddress, _ := cmd.Flags().GetString("reports-address")
			routerAddress, _ := cmd.Flags().GetString("router-address")
			viper.Set("controlplane-address", controlPlaneAddress)
			viper.Set("reports-address", reportsAddress)
			viper.Set("router-address", routerAddress)
			viper.Set("client-id", res.GetKey().GetKeyId())
			viper.Set("client-secret", res.GetKey().GetKey())
			viper.SetConfigPermissions(0o600)
			if err := viper.WriteConfigAs(configPath); err != nil {
				return fmt.Errorf("write config file %s: %w", configPath, err)
			}
			fmt.Fprintln(os.Stderr, "Saved configuration to", configPath)
			if err := column.WriteKV(tabout,
				"NetID", endpoint.NetID.String(),
				"Tenant ID", endpoint.ID,
				"Cluster ID", endpoint.ClusterID,
				"IAM Address", iamAddress,
				"Control Plane Address", controlPlaneAddress,
				"Router Address", routerAddress,
				"API Key ID", res.GetKey().GetKeyId(),
				"API Secret Key", res.GetKey().GetKey(),
				"API Key Rights", column.Rights(res.GetKey().GetRights()).String(),
				"API Key State", res.GetKey().GetState().String(),
			); err != nil {
				return fmt.Errorf("write configuration: %w", err)
			}
			return nil
		},
	}
)

func networkInitConfigPath(path string, readErr error) (string, error) {
	if path == "" {
		return ".pb.yaml", nil
	}
	// Allow a new file without overwriting an explicit file that failed to load.
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return "", fmt.Errorf("cannot initialize %s: %w", path, readErr)
	}
	return path, nil
}

func networkSettingsFlags() *flag.FlagSet {
	flags := new(flag.FlagSet)
	flags.String("name", "", "network name")
	flags.Bool("listed", false, "list network in catalog")
	flags.AddFlagSet(pbflag.NetID("delegated"))
	return flags
}

func init() {
	rootCmd.AddCommand(networkCmd)

	networkListCmd.Flags().String("name-contains", "", "filter networks by name")
	networkCmd.AddCommand(networkListCmd)

	networkCreateCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkCreateCmd.Flags().AddFlagSet(networkSettingsFlags())
	networkCreateCmd.Flags().AddFlagSet(pbflag.DevAddrBlocks(false))
	networkCreateCmd.Flags().AddFlagSet(pbflag.Target("target"))
	networkCreateCmd.Flags().AddFlagSet(pbflag.ContactInfo("admin"))
	networkCreateCmd.Flags().AddFlagSet(pbflag.ContactInfo("tech"))
	networkCmd.AddCommand(networkCreateCmd)

	networkGetCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkGetCmd.Flags().Bool("verbose", false, "verbose output")
	networkCmd.AddCommand(networkGetCmd)

	networkUpdateCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkUpdateCmd.Flags().AddFlagSet(networkSettingsFlags())
	networkUpdateCmd.Flags().AddFlagSet(pbflag.DevAddrBlocks(true))
	networkUpdateCmd.Flags().AddFlagSet(pbflag.ContactInfo("admin"))
	networkUpdateCmd.Flags().AddFlagSet(pbflag.ContactInfo("tech"))
	networkUpdateCmd.Flags().Bool("unset-delegated-net-id", false, "unset the delegated NetID")
	networkUpdateTargetCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkUpdateTargetCmd.Flags().AddFlagSet(pbflag.Target(""))
	networkUpdateCmd.AddCommand(networkUpdateTargetCmd)
	networkCmd.AddCommand(networkUpdateCmd)

	networkDeleteCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkDeleteTargetCmd.Flags().AddFlagSet(pbflag.NetID(""))
	networkDeleteCmd.AddCommand(networkDeleteTargetCmd)
	networkCmd.AddCommand(networkDeleteCmd)

	networkInitCmd.Flags().AddFlagSet(pbflag.Endpoint(""))
	networkInitCmd.Flags().AddFlagSet(pbflag.APIKeyRights(
		packetbroker.Right_READ_NETWORK,
		packetbroker.Right_READ_JOIN_SERVER,
		packetbroker.Right_READ_ROUTING_POLICY,
		packetbroker.Right_WRITE_ROUTING_POLICY,
		packetbroker.Right_READ_GATEWAY_VISIBILITY,
		packetbroker.Right_WRITE_GATEWAY_VISIBILITY,
		packetbroker.Right_READ_TRAFFIC,
		packetbroker.Right_WRITE_TRAFFIC,
		packetbroker.Right_READ_REPORT,
	))
	networkInitCmd.Flags().String("controlplane-address", "cp.packetbroker.net:443",
		`Packet Broker Control Plane address "host[:port]"`)
	networkInitCmd.Flags().String("reports-address", "reports.packetbroker.net:443",
		`Packet Broker Reporter address "host[:port]"`)
	networkInitCmd.Flags().String("router-address", "", `Packet Broker Router address "host[:port]"`)
	networkCmd.AddCommand(networkInitCmd)
}
