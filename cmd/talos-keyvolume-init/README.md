# Initialize a Talos key volume

The `keyVolume` encryption key kind uses a dedicated local block device. It is supported in `VolumeConfig` for `STATE` and `EPHEMERAL`. The same key device can serve both volumes on one node, but use a different device and seed for each node. Talos derives a different key for each volume and never contacts a key server.

## Initialize the separate device

Build the tool for the Linux helper that will prepare the device:

```sh
go build -o ./talos-keyvolume-init ./cmd/talos-keyvolume-init
```

On the helper, verify the exact device under `/dev/disk/by-id/` with `lsblk` and `wipefs --no-act`. It must be a new, unmounted, whole disk dedicated to this purpose, not the system disk or a disk with existing data. Run the initializer once, substituting the verified path:

```sh
sudo ./talos-keyvolume-init --initialize-blank-volume /dev/disk/by-id/scsi-example-key-disk
```

The initializer opens the device exclusively. It checks the first and last MiB, not the entire disk. It writes a random seed directly to the device and does not print it. Do not mount, format, or reinitialize the device. Never put the seed in machine configuration or logs.

## Configure a separate LUKS slot

Attach the initialized key volume to the Talos node. Use its stable device path **on that node**, which may differ from the path on the helper. For a device with an existing `nodeID` slot 0, add the key volume in a free slot:

```yaml
apiVersion: v1alpha1
kind: VolumeConfig
name: STATE
encryption:
  provider: luks2
  keys:
    - slot: 0
      nodeID: {}
    - slot: 1
      keyVolume:
        device: /dev/disk/by-id/scsi-example-key-disk
```

Use a second `VolumeConfig` for `EPHEMERAL` if needed. Keep an independently working slot until the new slot has been verified on the original partitions after a cold boot. Confirm the `STATE` encryption settings were persisted to `META` and the machine configuration to `STATE` before rebooting.

This kind uses a different LUKS token from KMS. It is not a drop-in replacement for a slot enrolled using the prototype's `kms.endpoint: keyvolume:///...`; preserve another working slot and enroll this type in a free slot.

The separate key device protects a copy of only the system disk, not access to both devices or the running machine. Without another working slot, loss of the key device makes the system disk unrecoverable.
