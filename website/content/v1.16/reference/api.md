---
title: API
description: Talos gRPC API reference.
---

## Table of Contents

- [common/common.proto](#common/common.proto)
    - [ContainerdInstance](#common.ContainerdInstance)
    - [Data](#common.Data)
    - [DataResponse](#common.DataResponse)
    - [Empty](#common.Empty)
    - [EmptyResponse](#common.EmptyResponse)
    - [Error](#common.Error)
    - [NetIP](#common.NetIP)
    - [NetIPPort](#common.NetIPPort)
    - [NetIPPrefix](#common.NetIPPrefix)
    - [PEMEncodedCertificate](#common.PEMEncodedCertificate)
    - [PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey)
    - [PEMEncodedKey](#common.PEMEncodedKey)
    - [URL](#common.URL)
  
    - [Code](#common.Code)
    - [ContainerDriver](#common.ContainerDriver)
    - [ContainerdNamespace](#common.ContainerdNamespace)
  
    - [File-level Extensions](#common/common.proto-extensions)
  
- [cluster/cluster.proto](#cluster/cluster.proto)
    - [ClusterInfo](#cluster.ClusterInfo)
    - [HealthCheckProgress](#cluster.HealthCheckProgress)
    - [HealthCheckRequest](#cluster.HealthCheckRequest)
  
    - [ClusterService](#cluster.ClusterService)
  
- [inspect/inspect.proto](#inspect/inspect.proto)
    - [ControllerDependencyEdge](#inspect.ControllerDependencyEdge)
    - [ControllerRuntimeDependenciesResponse](#inspect.ControllerRuntimeDependenciesResponse)
    - [ControllerRuntimeDependency](#inspect.ControllerRuntimeDependency)
  
    - [DependencyEdgeType](#inspect.DependencyEdgeType)
  
    - [InspectService](#inspect.InspectService)
  
- [machine/contentlibrary.proto](#machine/contentlibrary.proto)
    - [ContentLibraryServiceDeleteRequest](#machine.ContentLibraryServiceDeleteRequest)
    - [ContentLibraryServiceDeleteResponse](#machine.ContentLibraryServiceDeleteResponse)
    - [ContentLibraryServiceListRequest](#machine.ContentLibraryServiceListRequest)
    - [ContentLibraryServiceListResponse](#machine.ContentLibraryServiceListResponse)
    - [ContentLibraryServiceUploadDigests](#machine.ContentLibraryServiceUploadDigests)
    - [ContentLibraryServiceUploadInfo](#machine.ContentLibraryServiceUploadInfo)
    - [ContentLibraryServiceUploadRequest](#machine.ContentLibraryServiceUploadRequest)
    - [ContentLibraryServiceUploadResponse](#machine.ContentLibraryServiceUploadResponse)
  
    - [ContentLibraryService](#machine.ContentLibraryService)
  
- [machine/debug.proto](#machine/debug.proto)
    - [DebugContainerRunRequest](#machine.DebugContainerRunRequest)
    - [DebugContainerRunRequestSpec](#machine.DebugContainerRunRequestSpec)
    - [DebugContainerRunRequestSpec.EnvEntry](#machine.DebugContainerRunRequestSpec.EnvEntry)
    - [DebugContainerRunResponse](#machine.DebugContainerRunResponse)
    - [DebugContainerTerminalResize](#machine.DebugContainerTerminalResize)
  
    - [DebugContainerRunRequestSpec.Profile](#machine.DebugContainerRunRequestSpec.Profile)
  
    - [DebugService](#machine.DebugService)
  
- [machine/hypervisor.proto](#machine/hypervisor.proto)
    - [ConsoleAttach](#machine.ConsoleAttach)
    - [ConsoleRequest](#machine.ConsoleRequest)
    - [ConsoleResponse](#machine.ConsoleResponse)
    - [VNCAttach](#machine.VNCAttach)
    - [VNCRequest](#machine.VNCRequest)
    - [VNCResponse](#machine.VNCResponse)
    - [VirtualMachineRebootRequest](#machine.VirtualMachineRebootRequest)
    - [VirtualMachineRebootResponse](#machine.VirtualMachineRebootResponse)
    - [VirtualMachineScreenshotRequest](#machine.VirtualMachineScreenshotRequest)
    - [VirtualMachineStartRequest](#machine.VirtualMachineStartRequest)
    - [VirtualMachineStartResponse](#machine.VirtualMachineStartResponse)
    - [VirtualMachineStopRequest](#machine.VirtualMachineStopRequest)
    - [VirtualMachineStopResponse](#machine.VirtualMachineStopResponse)
  
    - [HypervisorService](#machine.HypervisorService)
  
- [machine/image.proto](#machine/image.proto)
    - [ImageServiceCredentials](#machine.ImageServiceCredentials)
    - [ImageServiceImportRequest](#machine.ImageServiceImportRequest)
    - [ImageServiceImportResponse](#machine.ImageServiceImportResponse)
    - [ImageServiceListRequest](#machine.ImageServiceListRequest)
    - [ImageServiceListResponse](#machine.ImageServiceListResponse)
    - [ImageServiceListResponse.LabelsEntry](#machine.ImageServiceListResponse.LabelsEntry)
    - [ImageServicePullLayerProgress](#machine.ImageServicePullLayerProgress)
    - [ImageServicePullProgress](#machine.ImageServicePullProgress)
    - [ImageServicePullRequest](#machine.ImageServicePullRequest)
    - [ImageServicePullResponse](#machine.ImageServicePullResponse)
    - [ImageServiceRemoveRequest](#machine.ImageServiceRemoveRequest)
    - [ImageServiceVerifyRequest](#machine.ImageServiceVerifyRequest)
    - [ImageServiceVerifyResponse](#machine.ImageServiceVerifyResponse)
  
    - [ImageServicePullLayerProgress.Status](#machine.ImageServicePullLayerProgress.Status)
  
    - [ImageService](#machine.ImageService)
  
- [machine/lifecycle.proto](#machine/lifecycle.proto)
    - [InstallArtifactsSource](#machine.InstallArtifactsSource)
    - [InstallDestination](#machine.InstallDestination)
    - [LifecycleServiceInstallProgress](#machine.LifecycleServiceInstallProgress)
    - [LifecycleServiceInstallRequest](#machine.LifecycleServiceInstallRequest)
    - [LifecycleServiceInstallResponse](#machine.LifecycleServiceInstallResponse)
    - [LifecycleServiceUpgradeRequest](#machine.LifecycleServiceUpgradeRequest)
    - [LifecycleServiceUpgradeResponse](#machine.LifecycleServiceUpgradeResponse)
  
    - [LifecycleService](#machine.LifecycleService)
  
- [machine/lvm.proto](#machine/lvm.proto)
    - [LVMServiceLogicalVolumeRemoveRequest](#machine.LVMServiceLogicalVolumeRemoveRequest)
    - [LVMServicePhysicalVolumeRemoveRequest](#machine.LVMServicePhysicalVolumeRemoveRequest)
    - [LVMServiceVolumeGroupRemoveRequest](#machine.LVMServiceVolumeGroupRemoveRequest)
  
    - [LVMService](#machine.LVMService)
  
- [machine/machine.proto](#machine/machine.proto)
    - [AddressEvent](#machine.AddressEvent)
    - [ApplyConfiguration](#machine.ApplyConfiguration)
    - [ApplyConfigurationRequest](#machine.ApplyConfigurationRequest)
    - [ApplyConfigurationResponse](#machine.ApplyConfigurationResponse)
    - [BPFInstruction](#machine.BPFInstruction)
    - [Bootstrap](#machine.Bootstrap)
    - [BootstrapRequest](#machine.BootstrapRequest)
    - [BootstrapResponse](#machine.BootstrapResponse)
    - [CNIConfig](#machine.CNIConfig)
    - [CPUFreqStats](#machine.CPUFreqStats)
    - [CPUFreqStatsResponse](#machine.CPUFreqStatsResponse)
    - [CPUInfo](#machine.CPUInfo)
    - [CPUInfoResponse](#machine.CPUInfoResponse)
    - [CPUStat](#machine.CPUStat)
    - [CPUsFreqStats](#machine.CPUsFreqStats)
    - [CPUsInfo](#machine.CPUsInfo)
    - [ClusterConfig](#machine.ClusterConfig)
    - [ClusterNetworkConfig](#machine.ClusterNetworkConfig)
    - [ConfigLoadErrorEvent](#machine.ConfigLoadErrorEvent)
    - [ConfigValidationErrorEvent](#machine.ConfigValidationErrorEvent)
    - [ConnectRecord](#machine.ConnectRecord)
    - [ConnectRecord.Process](#machine.ConnectRecord.Process)
    - [Container](#machine.Container)
    - [ContainerInfo](#machine.ContainerInfo)
    - [ContainersRequest](#machine.ContainersRequest)
    - [ContainersResponse](#machine.ContainersResponse)
    - [ControlPlaneConfig](#machine.ControlPlaneConfig)
    - [CopyRequest](#machine.CopyRequest)
    - [DHCPOptionsConfig](#machine.DHCPOptionsConfig)
    - [DiskStat](#machine.DiskStat)
    - [DiskStats](#machine.DiskStats)
    - [DiskStatsResponse](#machine.DiskStatsResponse)
    - [DiskUsageInfo](#machine.DiskUsageInfo)
    - [DiskUsageRequest](#machine.DiskUsageRequest)
    - [DmesgRequest](#machine.DmesgRequest)
    - [EtcdAlarm](#machine.EtcdAlarm)
    - [EtcdAlarmDisarm](#machine.EtcdAlarmDisarm)
    - [EtcdAlarmDisarmResponse](#machine.EtcdAlarmDisarmResponse)
    - [EtcdAlarmListResponse](#machine.EtcdAlarmListResponse)
    - [EtcdClusterDowngrade](#machine.EtcdClusterDowngrade)
    - [EtcdDefragment](#machine.EtcdDefragment)
    - [EtcdDefragmentResponse](#machine.EtcdDefragmentResponse)
    - [EtcdDowngradeCancel](#machine.EtcdDowngradeCancel)
    - [EtcdDowngradeCancelResponse](#machine.EtcdDowngradeCancelResponse)
    - [EtcdDowngradeEnable](#machine.EtcdDowngradeEnable)
    - [EtcdDowngradeEnableRequest](#machine.EtcdDowngradeEnableRequest)
    - [EtcdDowngradeEnableResponse](#machine.EtcdDowngradeEnableResponse)
    - [EtcdDowngradeValidate](#machine.EtcdDowngradeValidate)
    - [EtcdDowngradeValidateRequest](#machine.EtcdDowngradeValidateRequest)
    - [EtcdDowngradeValidateResponse](#machine.EtcdDowngradeValidateResponse)
    - [EtcdForfeitLeadership](#machine.EtcdForfeitLeadership)
    - [EtcdForfeitLeadershipRequest](#machine.EtcdForfeitLeadershipRequest)
    - [EtcdForfeitLeadershipResponse](#machine.EtcdForfeitLeadershipResponse)
    - [EtcdLeaveCluster](#machine.EtcdLeaveCluster)
    - [EtcdLeaveClusterRequest](#machine.EtcdLeaveClusterRequest)
    - [EtcdLeaveClusterResponse](#machine.EtcdLeaveClusterResponse)
    - [EtcdMember](#machine.EtcdMember)
    - [EtcdMemberAlarm](#machine.EtcdMemberAlarm)
    - [EtcdMemberListRequest](#machine.EtcdMemberListRequest)
    - [EtcdMemberListResponse](#machine.EtcdMemberListResponse)
    - [EtcdMemberStatus](#machine.EtcdMemberStatus)
    - [EtcdMembers](#machine.EtcdMembers)
    - [EtcdRecover](#machine.EtcdRecover)
    - [EtcdRecoverResponse](#machine.EtcdRecoverResponse)
    - [EtcdRemoveMember](#machine.EtcdRemoveMember)
    - [EtcdRemoveMemberByID](#machine.EtcdRemoveMemberByID)
    - [EtcdRemoveMemberByIDRequest](#machine.EtcdRemoveMemberByIDRequest)
    - [EtcdRemoveMemberByIDResponse](#machine.EtcdRemoveMemberByIDResponse)
    - [EtcdRemoveMemberRequest](#machine.EtcdRemoveMemberRequest)
    - [EtcdRemoveMemberResponse](#machine.EtcdRemoveMemberResponse)
    - [EtcdSnapshotRequest](#machine.EtcdSnapshotRequest)
    - [EtcdStatus](#machine.EtcdStatus)
    - [EtcdStatusResponse](#machine.EtcdStatusResponse)
    - [Event](#machine.Event)
    - [EventsRequest](#machine.EventsRequest)
    - [FeaturesInfo](#machine.FeaturesInfo)
    - [FileInfo](#machine.FileInfo)
    - [GenerateClientConfiguration](#machine.GenerateClientConfiguration)
    - [GenerateClientConfigurationRequest](#machine.GenerateClientConfigurationRequest)
    - [GenerateClientConfigurationResponse](#machine.GenerateClientConfigurationResponse)
    - [Hostname](#machine.Hostname)
    - [HostnameResponse](#machine.HostnameResponse)
    - [ImageListRequest](#machine.ImageListRequest)
    - [ImageListResponse](#machine.ImageListResponse)
    - [ImagePull](#machine.ImagePull)
    - [ImagePullRequest](#machine.ImagePullRequest)
    - [ImagePullResponse](#machine.ImagePullResponse)
    - [InstallConfig](#machine.InstallConfig)
    - [ListRequest](#machine.ListRequest)
    - [LoadAvg](#machine.LoadAvg)
    - [LoadAvgResponse](#machine.LoadAvgResponse)
    - [LogsContainer](#machine.LogsContainer)
    - [LogsContainersResponse](#machine.LogsContainersResponse)
    - [LogsRequest](#machine.LogsRequest)
    - [MachineConfig](#machine.MachineConfig)
    - [MachineStatusEvent](#machine.MachineStatusEvent)
    - [MachineStatusEvent.MachineStatus](#machine.MachineStatusEvent.MachineStatus)
    - [MachineStatusEvent.MachineStatus.UnmetCondition](#machine.MachineStatusEvent.MachineStatus.UnmetCondition)
    - [MemInfo](#machine.MemInfo)
    - [Memory](#machine.Memory)
    - [MemoryResponse](#machine.MemoryResponse)
    - [MetaDelete](#machine.MetaDelete)
    - [MetaDeleteRequest](#machine.MetaDeleteRequest)
    - [MetaDeleteResponse](#machine.MetaDeleteResponse)
    - [MetaWrite](#machine.MetaWrite)
    - [MetaWriteRequest](#machine.MetaWriteRequest)
    - [MetaWriteResponse](#machine.MetaWriteResponse)
    - [MountStat](#machine.MountStat)
    - [Mounts](#machine.Mounts)
    - [MountsResponse](#machine.MountsResponse)
    - [NetDev](#machine.NetDev)
    - [Netstat](#machine.Netstat)
    - [NetstatRequest](#machine.NetstatRequest)
    - [NetstatRequest.Feature](#machine.NetstatRequest.Feature)
    - [NetstatRequest.L4proto](#machine.NetstatRequest.L4proto)
    - [NetstatRequest.NetNS](#machine.NetstatRequest.NetNS)
    - [NetstatResponse](#machine.NetstatResponse)
    - [NetworkConfig](#machine.NetworkConfig)
    - [NetworkDeviceConfig](#machine.NetworkDeviceConfig)
    - [NetworkDeviceStats](#machine.NetworkDeviceStats)
    - [NetworkDeviceStatsResponse](#machine.NetworkDeviceStatsResponse)
    - [PacketCaptureRequest](#machine.PacketCaptureRequest)
    - [PhaseEvent](#machine.PhaseEvent)
    - [PlatformInfo](#machine.PlatformInfo)
    - [Process](#machine.Process)
    - [ProcessInfo](#machine.ProcessInfo)
    - [ProcessesResponse](#machine.ProcessesResponse)
    - [ReadRequest](#machine.ReadRequest)
    - [Reboot](#machine.Reboot)
    - [RebootRequest](#machine.RebootRequest)
    - [RebootResponse](#machine.RebootResponse)
    - [Reset](#machine.Reset)
    - [ResetPartitionSpec](#machine.ResetPartitionSpec)
    - [ResetRequest](#machine.ResetRequest)
    - [ResetResponse](#machine.ResetResponse)
    - [Restart](#machine.Restart)
    - [RestartEvent](#machine.RestartEvent)
    - [RestartRequest](#machine.RestartRequest)
    - [RestartResponse](#machine.RestartResponse)
    - [Rollback](#machine.Rollback)
    - [RollbackRequest](#machine.RollbackRequest)
    - [RollbackResponse](#machine.RollbackResponse)
    - [RouteConfig](#machine.RouteConfig)
    - [SequenceEvent](#machine.SequenceEvent)
    - [ServiceEvent](#machine.ServiceEvent)
    - [ServiceEvents](#machine.ServiceEvents)
    - [ServiceHealth](#machine.ServiceHealth)
    - [ServiceInfo](#machine.ServiceInfo)
    - [ServiceList](#machine.ServiceList)
    - [ServiceListResponse](#machine.ServiceListResponse)
    - [ServiceRestart](#machine.ServiceRestart)
    - [ServiceRestartRequest](#machine.ServiceRestartRequest)
    - [ServiceRestartResponse](#machine.ServiceRestartResponse)
    - [ServiceStart](#machine.ServiceStart)
    - [ServiceStartRequest](#machine.ServiceStartRequest)
    - [ServiceStartResponse](#machine.ServiceStartResponse)
    - [ServiceStateEvent](#machine.ServiceStateEvent)
    - [ServiceStop](#machine.ServiceStop)
    - [ServiceStopRequest](#machine.ServiceStopRequest)
    - [ServiceStopResponse](#machine.ServiceStopResponse)
    - [Shutdown](#machine.Shutdown)
    - [ShutdownRequest](#machine.ShutdownRequest)
    - [ShutdownResponse](#machine.ShutdownResponse)
    - [SoftIRQStat](#machine.SoftIRQStat)
    - [Stat](#machine.Stat)
    - [Stats](#machine.Stats)
    - [StatsRequest](#machine.StatsRequest)
    - [StatsResponse](#machine.StatsResponse)
    - [SystemStat](#machine.SystemStat)
    - [SystemStatResponse](#machine.SystemStatResponse)
    - [TaskEvent](#machine.TaskEvent)
    - [Upgrade](#machine.Upgrade)
    - [UpgradeRequest](#machine.UpgradeRequest)
    - [UpgradeResponse](#machine.UpgradeResponse)
    - [Version](#machine.Version)
    - [VersionInfo](#machine.VersionInfo)
    - [VersionResponse](#machine.VersionResponse)
    - [Xattr](#machine.Xattr)
  
    - [ApplyConfigurationRequest.Mode](#machine.ApplyConfigurationRequest.Mode)
    - [ConnectRecord.State](#machine.ConnectRecord.State)
    - [ConnectRecord.TimerActive](#machine.ConnectRecord.TimerActive)
    - [EtcdMemberAlarm.AlarmType](#machine.EtcdMemberAlarm.AlarmType)
    - [ListRequest.Type](#machine.ListRequest.Type)
    - [LogKind](#machine.LogKind)
    - [MachineConfig.MachineType](#machine.MachineConfig.MachineType)
    - [MachineStatusEvent.MachineStage](#machine.MachineStatusEvent.MachineStage)
    - [NetstatRequest.Filter](#machine.NetstatRequest.Filter)
    - [PhaseEvent.Action](#machine.PhaseEvent.Action)
    - [RebootRequest.Mode](#machine.RebootRequest.Mode)
    - [ResetRequest.WipeMode](#machine.ResetRequest.WipeMode)
    - [SequenceEvent.Action](#machine.SequenceEvent.Action)
    - [ServiceStateEvent.Action](#machine.ServiceStateEvent.Action)
    - [TaskEvent.Action](#machine.TaskEvent.Action)
    - [UpgradeRequest.RebootMode](#machine.UpgradeRequest.RebootMode)
  
    - [MachineService](#machine.MachineService)
  
- [machine/md.proto](#machine/md.proto)
    - [MDDestroyRequest](#machine.MDDestroyRequest)
  
    - [MDService](#machine.MDService)
  
- [machine/storage.proto](#machine/storage.proto)
    - [StorageServiceStatfsRequest](#machine.StorageServiceStatfsRequest)
    - [StorageServiceStatfsResponse](#machine.StorageServiceStatfsResponse)
  
    - [StorageService](#machine.StorageService)
  
- [machine/storagepool.proto](#machine/storagepool.proto)
    - [StoragePoolServiceDeleteRequest](#machine.StoragePoolServiceDeleteRequest)
    - [StoragePoolServiceDeleteResponse](#machine.StoragePoolServiceDeleteResponse)
    - [StoragePoolServiceListRequest](#machine.StoragePoolServiceListRequest)
    - [StoragePoolServiceListResponse](#machine.StoragePoolServiceListResponse)
  
    - [StoragePoolService](#machine.StoragePoolService)
  
- [resource/config/config.proto](#resource/config/config.proto)
    - [MachineConfigSpec](#resource.config.MachineConfigSpec)
    - [MachineTypeSpec](#resource.config.MachineTypeSpec)
  
    - [MachineType](#resource.config.MachineType)
  
- [resource/definitions/enums/enums.proto](#resource/definitions/enums/enums.proto)
    - [BlockEncryptionKeyType](#talos.resource.definitions.enums.BlockEncryptionKeyType)
    - [BlockEncryptionProviderType](#talos.resource.definitions.enums.BlockEncryptionProviderType)
    - [BlockFSParameterType](#talos.resource.definitions.enums.BlockFSParameterType)
    - [BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType)
    - [BlockNFSLocking](#talos.resource.definitions.enums.BlockNFSLocking)
    - [BlockNFSRecovery](#talos.resource.definitions.enums.BlockNFSRecovery)
    - [BlockNFSSecurity](#talos.resource.definitions.enums.BlockNFSSecurity)
    - [BlockNFSTransport](#talos.resource.definitions.enums.BlockNFSTransport)
    - [BlockNFSVersion](#talos.resource.definitions.enums.BlockNFSVersion)
    - [BlockVolumePhase](#talos.resource.definitions.enums.BlockVolumePhase)
    - [BlockVolumeType](#talos.resource.definitions.enums.BlockVolumeType)
    - [ContainersContainerDependencyCondition](#talos.resource.definitions.enums.ContainersContainerDependencyCondition)
    - [ContainersContainerHealth](#talos.resource.definitions.enums.ContainersContainerHealth)
    - [ContainersContainerImagePhase](#talos.resource.definitions.enums.ContainersContainerImagePhase)
    - [ContainersContainerInstancePhase](#talos.resource.definitions.enums.ContainersContainerInstancePhase)
    - [ContainersContainerRestartPolicy](#talos.resource.definitions.enums.ContainersContainerRestartPolicy)
    - [ContainersContainerState](#talos.resource.definitions.enums.ContainersContainerState)
    - [CriImageCacheCopyStatus](#talos.resource.definitions.enums.CriImageCacheCopyStatus)
    - [CriImageCacheStatus](#talos.resource.definitions.enums.CriImageCacheStatus)
    - [EtcdMembershipPhase](#talos.resource.definitions.enums.EtcdMembershipPhase)
    - [HardwarePCIDriverRebindPhase](#talos.resource.definitions.enums.HardwarePCIDriverRebindPhase)
    - [HypervisorCloudInitPhase](#talos.resource.definitions.enums.HypervisorCloudInitPhase)
    - [HypervisorContentLibraryPhase](#talos.resource.definitions.enums.HypervisorContentLibraryPhase)
    - [HypervisorVirtualMachineDiskPhase](#talos.resource.definitions.enums.HypervisorVirtualMachineDiskPhase)
    - [HypervisorhelpersPowerState](#talos.resource.definitions.enums.HypervisorhelpersPowerState)
    - [HypervisorhelpersVirtualMachineDiskBus](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskBus)
    - [HypervisorhelpersVirtualMachineDiskFormat](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskFormat)
    - [HypervisorhelpersVirtualMachineDiskType](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskType)
    - [HypervisorhelpersVirtualMachineFirmwareType](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineFirmwareType)
    - [HypervisorhelpersVirtualMachineInterfaceAttachment](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineInterfaceAttachment)
    - [HypervisorhelpersVirtualMachineNUMAMode](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineNUMAMode)
    - [HypervisorhelpersVirtualMachinePowerState](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState)
    - [HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy)
    - [HypervisorhelpersVirtualMachineProfileCPUMode](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUMode)
    - [HypervisorhelpersVirtualMachineProfilePITTickPolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfilePITTickPolicy)
    - [HypervisorhelpersVirtualMachineProfileRTCTickPolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileRTCTickPolicy)
    - [HypervisorhelpersVirtualMachineStage](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineStage)
    - [KubespanPeerState](#talos.resource.definitions.enums.KubespanPeerState)
    - [MachineType](#talos.resource.definitions.enums.MachineType)
    - [NethelpersADLACPActive](#talos.resource.definitions.enums.NethelpersADLACPActive)
    - [NethelpersADSelect](#talos.resource.definitions.enums.NethelpersADSelect)
    - [NethelpersARPAllTargets](#talos.resource.definitions.enums.NethelpersARPAllTargets)
    - [NethelpersARPValidate](#talos.resource.definitions.enums.NethelpersARPValidate)
    - [NethelpersAddressFlag](#talos.resource.definitions.enums.NethelpersAddressFlag)
    - [NethelpersAddressSortAlgorithm](#talos.resource.definitions.enums.NethelpersAddressSortAlgorithm)
    - [NethelpersAutoHostnameKind](#talos.resource.definitions.enums.NethelpersAutoHostnameKind)
    - [NethelpersBGPSessionState](#talos.resource.definitions.enums.NethelpersBGPSessionState)
    - [NethelpersBondMode](#talos.resource.definitions.enums.NethelpersBondMode)
    - [NethelpersBondXmitHashPolicy](#talos.resource.definitions.enums.NethelpersBondXmitHashPolicy)
    - [NethelpersClientIdentifier](#talos.resource.definitions.enums.NethelpersClientIdentifier)
    - [NethelpersConntrackState](#talos.resource.definitions.enums.NethelpersConntrackState)
    - [NethelpersDNSProtocol](#talos.resource.definitions.enums.NethelpersDNSProtocol)
    - [NethelpersDuplex](#talos.resource.definitions.enums.NethelpersDuplex)
    - [NethelpersFailOverMAC](#talos.resource.definitions.enums.NethelpersFailOverMAC)
    - [NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily)
    - [NethelpersICMPType](#talos.resource.definitions.enums.NethelpersICMPType)
    - [NethelpersLACPRate](#talos.resource.definitions.enums.NethelpersLACPRate)
    - [NethelpersLinkType](#talos.resource.definitions.enums.NethelpersLinkType)
    - [NethelpersMacvlanMode](#talos.resource.definitions.enums.NethelpersMacvlanMode)
    - [NethelpersMatchOperator](#talos.resource.definitions.enums.NethelpersMatchOperator)
    - [NethelpersNfTablesChainHook](#talos.resource.definitions.enums.NethelpersNfTablesChainHook)
    - [NethelpersNfTablesChainPriority](#talos.resource.definitions.enums.NethelpersNfTablesChainPriority)
    - [NethelpersNfTablesVerdict](#talos.resource.definitions.enums.NethelpersNfTablesVerdict)
    - [NethelpersOperationalState](#talos.resource.definitions.enums.NethelpersOperationalState)
    - [NethelpersPort](#talos.resource.definitions.enums.NethelpersPort)
    - [NethelpersPrimaryReselect](#talos.resource.definitions.enums.NethelpersPrimaryReselect)
    - [NethelpersProtocol](#talos.resource.definitions.enums.NethelpersProtocol)
    - [NethelpersRouteFlag](#talos.resource.definitions.enums.NethelpersRouteFlag)
    - [NethelpersRouteProtocol](#talos.resource.definitions.enums.NethelpersRouteProtocol)
    - [NethelpersRouteType](#talos.resource.definitions.enums.NethelpersRouteType)
    - [NethelpersRoutingRuleAction](#talos.resource.definitions.enums.NethelpersRoutingRuleAction)
    - [NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable)
    - [NethelpersScope](#talos.resource.definitions.enums.NethelpersScope)
    - [NethelpersVLANProtocol](#talos.resource.definitions.enums.NethelpersVLANProtocol)
    - [NethelpersWOLMode](#talos.resource.definitions.enums.NethelpersWOLMode)
    - [NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer)
    - [NetworkOperator](#talos.resource.definitions.enums.NetworkOperator)
    - [RuntimeFIPSState](#talos.resource.definitions.enums.RuntimeFIPSState)
    - [RuntimeKernelModuleState](#talos.resource.definitions.enums.RuntimeKernelModuleState)
    - [RuntimeKernelModuleType](#talos.resource.definitions.enums.RuntimeKernelModuleType)
    - [RuntimeLockdownState](#talos.resource.definitions.enums.RuntimeLockdownState)
    - [RuntimeMachineStage](#talos.resource.definitions.enums.RuntimeMachineStage)
    - [RuntimeSELinuxState](#talos.resource.definitions.enums.RuntimeSELinuxState)
    - [RuntimeUnattendedInstallPhase](#talos.resource.definitions.enums.RuntimeUnattendedInstallPhase)
    - [StorageLVMLogicalVolumeType](#talos.resource.definitions.enums.StorageLVMLogicalVolumeType)
    - [StorageMDArrayPhase](#talos.resource.definitions.enums.StorageMDArrayPhase)
    - [StorageMDLevel](#talos.resource.definitions.enums.StorageMDLevel)
    - [StorageMDMetadata](#talos.resource.definitions.enums.StorageMDMetadata)
    - [StorageStoragePoolPhase](#talos.resource.definitions.enums.StorageStoragePoolPhase)
    - [StorageStoragePoolVolumeCopyPhase](#talos.resource.definitions.enums.StorageStoragePoolVolumeCopyPhase)
    - [StorageStoragePoolVolumePhase](#talos.resource.definitions.enums.StorageStoragePoolVolumePhase)
  
- [resource/definitions/block/block.proto](#resource/definitions/block/block.proto)
    - [BootDiskSpec](#talos.resource.definitions.block.BootDiskSpec)
    - [DeviceSpec](#talos.resource.definitions.block.DeviceSpec)
    - [DiscoveredVolumeSpec](#talos.resource.definitions.block.DiscoveredVolumeSpec)
    - [DiscoveredVolumesStatusSpec](#talos.resource.definitions.block.DiscoveredVolumesStatusSpec)
    - [DiscoveryRefreshRequestSpec](#talos.resource.definitions.block.DiscoveryRefreshRequestSpec)
    - [DiscoveryRefreshStatusSpec](#talos.resource.definitions.block.DiscoveryRefreshStatusSpec)
    - [DiskSelector](#talos.resource.definitions.block.DiskSelector)
    - [DiskSpec](#talos.resource.definitions.block.DiskSpec)
    - [EncryptionKey](#talos.resource.definitions.block.EncryptionKey)
    - [EncryptionSpec](#talos.resource.definitions.block.EncryptionSpec)
    - [FSScrubScheduleSpec](#talos.resource.definitions.block.FSScrubScheduleSpec)
    - [FSScrubStatusSpec](#talos.resource.definitions.block.FSScrubStatusSpec)
    - [FilesystemSpec](#talos.resource.definitions.block.FilesystemSpec)
    - [LocatorSpec](#talos.resource.definitions.block.LocatorSpec)
    - [MountRequestSpec](#talos.resource.definitions.block.MountRequestSpec)
    - [MountSpec](#talos.resource.definitions.block.MountSpec)
    - [MountStatusSpec](#talos.resource.definitions.block.MountStatusSpec)
    - [ParameterSpec](#talos.resource.definitions.block.ParameterSpec)
    - [PartitionSpec](#talos.resource.definitions.block.PartitionSpec)
    - [ProvisioningSpec](#talos.resource.definitions.block.ProvisioningSpec)
    - [SMARTAttribute](#talos.resource.definitions.block.SMARTAttribute)
    - [SMARTStatusSpec](#talos.resource.definitions.block.SMARTStatusSpec)
    - [SwapStatusSpec](#talos.resource.definitions.block.SwapStatusSpec)
    - [SymlinkProvisioningSpec](#talos.resource.definitions.block.SymlinkProvisioningSpec)
    - [SymlinkSpec](#talos.resource.definitions.block.SymlinkSpec)
    - [SystemDiskSpec](#talos.resource.definitions.block.SystemDiskSpec)
    - [TPMEncryptionOptionsInfo](#talos.resource.definitions.block.TPMEncryptionOptionsInfo)
    - [TrimOptionsSpec](#talos.resource.definitions.block.TrimOptionsSpec)
    - [UserDiskConfigStatusSpec](#talos.resource.definitions.block.UserDiskConfigStatusSpec)
    - [VolumeConfigSpec](#talos.resource.definitions.block.VolumeConfigSpec)
    - [VolumeMountRequestSpec](#talos.resource.definitions.block.VolumeMountRequestSpec)
    - [VolumeMountStatusSpec](#talos.resource.definitions.block.VolumeMountStatusSpec)
    - [VolumeStatusSpec](#talos.resource.definitions.block.VolumeStatusSpec)
    - [VolumeTrimScheduleSpec](#talos.resource.definitions.block.VolumeTrimScheduleSpec)
    - [ZswapStatusSpec](#talos.resource.definitions.block.ZswapStatusSpec)
  
- [resource/definitions/cluster/cluster.proto](#resource/definitions/cluster/cluster.proto)
    - [AffiliateSpec](#talos.resource.definitions.cluster.AffiliateSpec)
    - [ConfigSpec](#talos.resource.definitions.cluster.ConfigSpec)
    - [ControlPlane](#talos.resource.definitions.cluster.ControlPlane)
    - [IdentitySpec](#talos.resource.definitions.cluster.IdentitySpec)
    - [InfoSpec](#talos.resource.definitions.cluster.InfoSpec)
    - [KubeSpanAffiliateSpec](#talos.resource.definitions.cluster.KubeSpanAffiliateSpec)
    - [MemberSpec](#talos.resource.definitions.cluster.MemberSpec)
    - [NodeTopologySpec](#talos.resource.definitions.cluster.NodeTopologySpec)
    - [ServiceEndpoint](#talos.resource.definitions.cluster.ServiceEndpoint)
    - [TopologySpec](#talos.resource.definitions.cluster.TopologySpec)
  
- [resource/definitions/containers/containers.proto](#resource/definitions/containers/containers.proto)
    - [ContainerDependencySpec](#talos.resource.definitions.containers.ContainerDependencySpec)
    - [ContainerDependencyStatusSpec](#talos.resource.definitions.containers.ContainerDependencyStatusSpec)
    - [ContainerDependsOnSpec](#talos.resource.definitions.containers.ContainerDependsOnSpec)
    - [ContainerDeviceSpec](#talos.resource.definitions.containers.ContainerDeviceSpec)
    - [ContainerHealthCheckSpec](#talos.resource.definitions.containers.ContainerHealthCheckSpec)
    - [ContainerHealthStatusSpec](#talos.resource.definitions.containers.ContainerHealthStatusSpec)
    - [ContainerImageSpec](#talos.resource.definitions.containers.ContainerImageSpec)
    - [ContainerImageStatusSpec](#talos.resource.definitions.containers.ContainerImageStatusSpec)
    - [ContainerInstanceSpecSpec](#talos.resource.definitions.containers.ContainerInstanceSpecSpec)
    - [ContainerInstanceStatusSpec](#talos.resource.definitions.containers.ContainerInstanceStatusSpec)
    - [ContainerLifecycleSpec](#talos.resource.definitions.containers.ContainerLifecycleSpec)
    - [ContainerMountSpec](#talos.resource.definitions.containers.ContainerMountSpec)
    - [ContainerMountStatusSpec](#talos.resource.definitions.containers.ContainerMountStatusSpec)
    - [ContainerNetworkInterfaceSpec](#talos.resource.definitions.containers.ContainerNetworkInterfaceSpec)
    - [ContainerNetworkSpec](#talos.resource.definitions.containers.ContainerNetworkSpec)
    - [ContainerNetworkStatusSpec](#talos.resource.definitions.containers.ContainerNetworkStatusSpec)
    - [ContainerResourcesSpec](#talos.resource.definitions.containers.ContainerResourcesSpec)
    - [ContainerRestartSpec](#talos.resource.definitions.containers.ContainerRestartSpec)
    - [ContainerRouteSpec](#talos.resource.definitions.containers.ContainerRouteSpec)
    - [ContainerRunAsSpec](#talos.resource.definitions.containers.ContainerRunAsSpec)
    - [ContainerRunStatusSpec](#talos.resource.definitions.containers.ContainerRunStatusSpec)
    - [ContainerSecuritySpec](#talos.resource.definitions.containers.ContainerSecuritySpec)
    - [ContainerSpecSpec](#talos.resource.definitions.containers.ContainerSpecSpec)
    - [ContainerStatusSpec](#talos.resource.definitions.containers.ContainerStatusSpec)
    - [ResolvedDeviceSpec](#talos.resource.definitions.containers.ResolvedDeviceSpec)
    - [ResolvedMountSpec](#talos.resource.definitions.containers.ResolvedMountSpec)
  
- [resource/definitions/cri/cri.proto](#resource/definitions/cri/cri.proto)
    - [BaseRuntimeSpecConfigSpec](#talos.resource.definitions.cri.BaseRuntimeSpecConfigSpec)
    - [CustomizationConfigSpec](#talos.resource.definitions.cri.CustomizationConfigSpec)
    - [ImageCacheConfigSpec](#talos.resource.definitions.cri.ImageCacheConfigSpec)
    - [RegistriesConfigSpec](#talos.resource.definitions.cri.RegistriesConfigSpec)
    - [RegistriesConfigSpec.RegistryAuthsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryAuthsEntry)
    - [RegistriesConfigSpec.RegistryMirrorsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryMirrorsEntry)
    - [RegistriesConfigSpec.RegistryTlSsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryTlSsEntry)
    - [RegistryAuthConfig](#talos.resource.definitions.cri.RegistryAuthConfig)
    - [RegistryEndpointConfig](#talos.resource.definitions.cri.RegistryEndpointConfig)
    - [RegistryMirrorConfig](#talos.resource.definitions.cri.RegistryMirrorConfig)
    - [RegistryTLSConfig](#talos.resource.definitions.cri.RegistryTLSConfig)
    - [SeccompProfileSpec](#talos.resource.definitions.cri.SeccompProfileSpec)
  
- [resource/definitions/etcd/etcd.proto](#resource/definitions/etcd/etcd.proto)
    - [ArgValues](#talos.resource.definitions.etcd.ArgValues)
    - [BootstrapRequestSpec](#talos.resource.definitions.etcd.BootstrapRequestSpec)
    - [ClientSpecSpec](#talos.resource.definitions.etcd.ClientSpecSpec)
    - [ConfigSpec](#talos.resource.definitions.etcd.ConfigSpec)
    - [ConfigSpec.ExtraArgsEntry](#talos.resource.definitions.etcd.ConfigSpec.ExtraArgsEntry)
    - [LaunchSpecSpec](#talos.resource.definitions.etcd.LaunchSpecSpec)
    - [MemberSpec](#talos.resource.definitions.etcd.MemberSpec)
    - [MembershipSpecSpec](#talos.resource.definitions.etcd.MembershipSpecSpec)
    - [MembershipStatusSpec](#talos.resource.definitions.etcd.MembershipStatusSpec)
    - [PKIStatusSpec](#talos.resource.definitions.etcd.PKIStatusSpec)
    - [ServiceSpecSpec](#talos.resource.definitions.etcd.ServiceSpecSpec)
    - [SpecSpec](#talos.resource.definitions.etcd.SpecSpec)
    - [SpecSpec.ExtraArgsEntry](#talos.resource.definitions.etcd.SpecSpec.ExtraArgsEntry)
  
- [resource/definitions/extensions/extensions.proto](#resource/definitions/extensions/extensions.proto)
    - [Compatibility](#talos.resource.definitions.extensions.Compatibility)
    - [Constraint](#talos.resource.definitions.extensions.Constraint)
    - [Layer](#talos.resource.definitions.extensions.Layer)
    - [Metadata](#talos.resource.definitions.extensions.Metadata)
  
- [resource/definitions/files/files.proto](#resource/definitions/files/files.proto)
    - [EtcFileSpecSpec](#talos.resource.definitions.files.EtcFileSpecSpec)
    - [EtcFileStatusSpec](#talos.resource.definitions.files.EtcFileStatusSpec)
    - [InlineDataVolumeMountRequestSpec](#talos.resource.definitions.files.InlineDataVolumeMountRequestSpec)
    - [InlineDataVolumeMountStatusSpec](#talos.resource.definitions.files.InlineDataVolumeMountStatusSpec)
    - [InlineDataVolumeStatusSpec](#talos.resource.definitions.files.InlineDataVolumeStatusSpec)
  
- [resource/definitions/hardware/hardware.proto](#resource/definitions/hardware/hardware.proto)
    - [BMCDeviceSpec](#talos.resource.definitions.hardware.BMCDeviceSpec)
    - [CPUCoreSpec](#talos.resource.definitions.hardware.CPUCoreSpec)
    - [CPUScalingSpecSpec](#talos.resource.definitions.hardware.CPUScalingSpecSpec)
    - [CPUScalingStatusSpec](#talos.resource.definitions.hardware.CPUScalingStatusSpec)
    - [MemoryModuleSpec](#talos.resource.definitions.hardware.MemoryModuleSpec)
    - [NUMANodeSpec](#talos.resource.definitions.hardware.NUMANodeSpec)
    - [NUMATopologySpec](#talos.resource.definitions.hardware.NUMATopologySpec)
    - [PCIDeviceSpec](#talos.resource.definitions.hardware.PCIDeviceSpec)
    - [PCIDriverRebindConfigSpec](#talos.resource.definitions.hardware.PCIDriverRebindConfigSpec)
    - [PCIDriverRebindStatusSpec](#talos.resource.definitions.hardware.PCIDriverRebindStatusSpec)
    - [ProcessorSpec](#talos.resource.definitions.hardware.ProcessorSpec)
    - [SystemInformationSpec](#talos.resource.definitions.hardware.SystemInformationSpec)
  
- [resource/definitions/hypervisor/hypervisor.proto](#resource/definitions/hypervisor/hypervisor.proto)
    - [CloudInitSpecSpec](#talos.resource.definitions.hypervisor.CloudInitSpecSpec)
    - [CloudInitStatusSpec](#talos.resource.definitions.hypervisor.CloudInitStatusSpec)
    - [ContentLibraryStatusSpec](#talos.resource.definitions.hypervisor.ContentLibraryStatusSpec)
    - [VirtualMachineAgentSpec](#talos.resource.definitions.hypervisor.VirtualMachineAgentSpec)
    - [VirtualMachineCPUPlacementSpec](#talos.resource.definitions.hypervisor.VirtualMachineCPUPlacementSpec)
    - [VirtualMachineCPUSpec](#talos.resource.definitions.hypervisor.VirtualMachineCPUSpec)
    - [VirtualMachineCPUTopologySpec](#talos.resource.definitions.hypervisor.VirtualMachineCPUTopologySpec)
    - [VirtualMachineCloudInitSpec](#talos.resource.definitions.hypervisor.VirtualMachineCloudInitSpec)
    - [VirtualMachineConsoleSpec](#talos.resource.definitions.hypervisor.VirtualMachineConsoleSpec)
    - [VirtualMachineDiskFromImageSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskFromImageSpec)
    - [VirtualMachineDiskProvisionSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskProvisionSpec)
    - [VirtualMachineDiskSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskSpec)
    - [VirtualMachineDiskStatusSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskStatusSpec)
    - [VirtualMachineDomainSpecSpec](#talos.resource.definitions.hypervisor.VirtualMachineDomainSpecSpec)
    - [VirtualMachineDomainStatusSpec](#talos.resource.definitions.hypervisor.VirtualMachineDomainStatusSpec)
    - [VirtualMachineFirmwareSpec](#talos.resource.definitions.hypervisor.VirtualMachineFirmwareSpec)
    - [VirtualMachineGuestInterfaceSpec](#talos.resource.definitions.hypervisor.VirtualMachineGuestInterfaceSpec)
    - [VirtualMachineGuestSpec](#talos.resource.definitions.hypervisor.VirtualMachineGuestSpec)
    - [VirtualMachineInterfaceSpec](#talos.resource.definitions.hypervisor.VirtualMachineInterfaceSpec)
    - [VirtualMachineLifecycleSpec](#talos.resource.definitions.hypervisor.VirtualMachineLifecycleSpec)
    - [VirtualMachineMemoryBallooningSpec](#talos.resource.definitions.hypervisor.VirtualMachineMemoryBallooningSpec)
    - [VirtualMachineMemoryNUMASpec](#talos.resource.definitions.hypervisor.VirtualMachineMemoryNUMASpec)
    - [VirtualMachineMemorySpec](#talos.resource.definitions.hypervisor.VirtualMachineMemorySpec)
    - [VirtualMachinePowerOverrideSpec](#talos.resource.definitions.hypervisor.VirtualMachinePowerOverrideSpec)
    - [VirtualMachineProfileCPUFeatureSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileCPUFeatureSpec)
    - [VirtualMachineProfileCPUSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileCPUSpec)
    - [VirtualMachineProfileSpecSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileSpecSpec)
    - [VirtualMachineProfileTimersSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileTimersSpec)
    - [VirtualMachineSpecSpec](#talos.resource.definitions.hypervisor.VirtualMachineSpecSpec)
    - [VirtualMachineStatusSpec](#talos.resource.definitions.hypervisor.VirtualMachineStatusSpec)
    - [VirtualMachineVCPUPinSpec](#talos.resource.definitions.hypervisor.VirtualMachineVCPUPinSpec)
    - [VirtualMachineVideoSpec](#talos.resource.definitions.hypervisor.VirtualMachineVideoSpec)
  
- [resource/definitions/proto/proto.proto](#resource/definitions/proto/proto.proto)
    - [LinuxIDMapping](#talos.resource.definitions.proto.LinuxIDMapping)
    - [Mount](#talos.resource.definitions.proto.Mount)
  
- [resource/definitions/k8s/k8s.proto](#resource/definitions/k8s/k8s.proto)
    - [APIServerConfigSpec](#talos.resource.definitions.k8s.APIServerConfigSpec)
    - [APIServerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.APIServerConfigSpec.EnvironmentVariablesEntry)
    - [APIServerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.APIServerConfigSpec.ExtraArgsEntry)
    - [APIServerStatusSpec](#talos.resource.definitions.k8s.APIServerStatusSpec)
    - [AdmissionControlConfigSpec](#talos.resource.definitions.k8s.AdmissionControlConfigSpec)
    - [AdmissionPluginSpec](#talos.resource.definitions.k8s.AdmissionPluginSpec)
    - [ArgValues](#talos.resource.definitions.k8s.ArgValues)
    - [AuditPolicyConfigSpec](#talos.resource.definitions.k8s.AuditPolicyConfigSpec)
    - [AuthenticationConfigSpec](#talos.resource.definitions.k8s.AuthenticationConfigSpec)
    - [AuthenticationTokenWebhookSpec](#talos.resource.definitions.k8s.AuthenticationTokenWebhookSpec)
    - [AuthorizationAuthorizersSpec](#talos.resource.definitions.k8s.AuthorizationAuthorizersSpec)
    - [AuthorizationConfigSpec](#talos.resource.definitions.k8s.AuthorizationConfigSpec)
    - [BootstrapManifestsConfigSpec](#talos.resource.definitions.k8s.BootstrapManifestsConfigSpec)
    - [ConfigStatusSpec](#talos.resource.definitions.k8s.ConfigStatusSpec)
    - [ControllerManagerConfigSpec](#talos.resource.definitions.k8s.ControllerManagerConfigSpec)
    - [ControllerManagerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.ControllerManagerConfigSpec.EnvironmentVariablesEntry)
    - [ControllerManagerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.ControllerManagerConfigSpec.ExtraArgsEntry)
    - [EndpointSpec](#talos.resource.definitions.k8s.EndpointSpec)
    - [EtcdEncryptionConfigSpec](#talos.resource.definitions.k8s.EtcdEncryptionConfigSpec)
    - [ExtraManifest](#talos.resource.definitions.k8s.ExtraManifest)
    - [ExtraManifest.ExtraHeadersEntry](#talos.resource.definitions.k8s.ExtraManifest.ExtraHeadersEntry)
    - [ExtraManifestsConfigSpec](#talos.resource.definitions.k8s.ExtraManifestsConfigSpec)
    - [ExtraVolume](#talos.resource.definitions.k8s.ExtraVolume)
    - [KubePrismConfigSpec](#talos.resource.definitions.k8s.KubePrismConfigSpec)
    - [KubePrismEndpoint](#talos.resource.definitions.k8s.KubePrismEndpoint)
    - [KubePrismEndpointsSpec](#talos.resource.definitions.k8s.KubePrismEndpointsSpec)
    - [KubePrismStatusesSpec](#talos.resource.definitions.k8s.KubePrismStatusesSpec)
    - [KubeletConfigSpec](#talos.resource.definitions.k8s.KubeletConfigSpec)
    - [KubeletConfigSpec.CredentialProviderFilesEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.CredentialProviderFilesEntry)
    - [KubeletConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.ExtraArgsEntry)
    - [KubeletConfigSpec.RegisterWithTaintsEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.RegisterWithTaintsEntry)
    - [KubeletKubeconfigSpec](#talos.resource.definitions.k8s.KubeletKubeconfigSpec)
    - [KubeletSpecSpec](#talos.resource.definitions.k8s.KubeletSpecSpec)
    - [KubeletSpecSpec.CredentialProviderFilesEntry](#talos.resource.definitions.k8s.KubeletSpecSpec.CredentialProviderFilesEntry)
    - [KubeletStatusSpec](#talos.resource.definitions.k8s.KubeletStatusSpec)
    - [ManifestSpec](#talos.resource.definitions.k8s.ManifestSpec)
    - [ManifestStatusSpec](#talos.resource.definitions.k8s.ManifestStatusSpec)
    - [NodeAnnotationSpecSpec](#talos.resource.definitions.k8s.NodeAnnotationSpecSpec)
    - [NodeIPConfigSpec](#talos.resource.definitions.k8s.NodeIPConfigSpec)
    - [NodeIPSpec](#talos.resource.definitions.k8s.NodeIPSpec)
    - [NodeLabelSpecSpec](#talos.resource.definitions.k8s.NodeLabelSpecSpec)
    - [NodeStatusSpec](#talos.resource.definitions.k8s.NodeStatusSpec)
    - [NodeStatusSpec.AnnotationsEntry](#talos.resource.definitions.k8s.NodeStatusSpec.AnnotationsEntry)
    - [NodeStatusSpec.LabelsEntry](#talos.resource.definitions.k8s.NodeStatusSpec.LabelsEntry)
    - [NodeTaintSpecSpec](#talos.resource.definitions.k8s.NodeTaintSpecSpec)
    - [NodenameSpec](#talos.resource.definitions.k8s.NodenameSpec)
    - [Resources](#talos.resource.definitions.k8s.Resources)
    - [Resources.LimitsEntry](#talos.resource.definitions.k8s.Resources.LimitsEntry)
    - [Resources.RequestsEntry](#talos.resource.definitions.k8s.Resources.RequestsEntry)
    - [SchedulerConfigSpec](#talos.resource.definitions.k8s.SchedulerConfigSpec)
    - [SchedulerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.SchedulerConfigSpec.EnvironmentVariablesEntry)
    - [SchedulerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.SchedulerConfigSpec.ExtraArgsEntry)
    - [SecretsStatusSpec](#talos.resource.definitions.k8s.SecretsStatusSpec)
    - [SingleManifest](#talos.resource.definitions.k8s.SingleManifest)
    - [StaticPodServerStatusSpec](#talos.resource.definitions.k8s.StaticPodServerStatusSpec)
    - [StaticPodSpec](#talos.resource.definitions.k8s.StaticPodSpec)
    - [StaticPodStatusSpec](#talos.resource.definitions.k8s.StaticPodStatusSpec)
  
- [resource/definitions/kubeaccess/kubeaccess.proto](#resource/definitions/kubeaccess/kubeaccess.proto)
    - [ConfigSpec](#talos.resource.definitions.kubeaccess.ConfigSpec)
  
- [resource/definitions/kubespan/kubespan.proto](#resource/definitions/kubespan/kubespan.proto)
    - [ConfigSpec](#talos.resource.definitions.kubespan.ConfigSpec)
    - [EndpointSpec](#talos.resource.definitions.kubespan.EndpointSpec)
    - [IdentitySpec](#talos.resource.definitions.kubespan.IdentitySpec)
    - [PeerSpecSpec](#talos.resource.definitions.kubespan.PeerSpecSpec)
    - [PeerStatusSpec](#talos.resource.definitions.kubespan.PeerStatusSpec)
  
- [resource/definitions/runtime/runtime.proto](#resource/definitions/runtime/runtime.proto)
    - [APIServiceConfigSpec](#talos.resource.definitions.runtime.APIServiceConfigSpec)
    - [BootIDSpec](#talos.resource.definitions.runtime.BootIDSpec)
    - [BootPartitionStatusSpec](#talos.resource.definitions.runtime.BootPartitionStatusSpec)
    - [BootedEntrySpec](#talos.resource.definitions.runtime.BootedEntrySpec)
    - [CPUPartitionPoolSpec](#talos.resource.definitions.runtime.CPUPartitionPoolSpec)
    - [CPUPartitionSliceSpec](#talos.resource.definitions.runtime.CPUPartitionSliceSpec)
    - [CPUPartitionSpecSpec](#talos.resource.definitions.runtime.CPUPartitionSpecSpec)
    - [CPUPartitionSpecSpec.RootsEntry](#talos.resource.definitions.runtime.CPUPartitionSpecSpec.RootsEntry)
    - [CPUPartitionStatusSpec](#talos.resource.definitions.runtime.CPUPartitionStatusSpec)
    - [DevicesStatusSpec](#talos.resource.definitions.runtime.DevicesStatusSpec)
    - [DiagnosticSpec](#talos.resource.definitions.runtime.DiagnosticSpec)
    - [EnvironmentSpec](#talos.resource.definitions.runtime.EnvironmentSpec)
    - [EventSinkConfigSpec](#talos.resource.definitions.runtime.EventSinkConfigSpec)
    - [ExtensionServiceConfigFile](#talos.resource.definitions.runtime.ExtensionServiceConfigFile)
    - [ExtensionServiceConfigSpec](#talos.resource.definitions.runtime.ExtensionServiceConfigSpec)
    - [ExtensionServiceConfigStatusSpec](#talos.resource.definitions.runtime.ExtensionServiceConfigStatusSpec)
    - [ImageFactorySchematicSpec](#talos.resource.definitions.runtime.ImageFactorySchematicSpec)
    - [KernelCmdlineSpec](#talos.resource.definitions.runtime.KernelCmdlineSpec)
    - [KernelModuleSpecSpec](#talos.resource.definitions.runtime.KernelModuleSpecSpec)
    - [KernelModuleStatusSpec](#talos.resource.definitions.runtime.KernelModuleStatusSpec)
    - [KernelParamSpecSpec](#talos.resource.definitions.runtime.KernelParamSpecSpec)
    - [KernelParamStatusSpec](#talos.resource.definitions.runtime.KernelParamStatusSpec)
    - [KmsgLogConfigSpec](#talos.resource.definitions.runtime.KmsgLogConfigSpec)
    - [KmsgLogDestination](#talos.resource.definitions.runtime.KmsgLogDestination)
    - [KmsgLogDestination.ExtraTagsEntry](#talos.resource.definitions.runtime.KmsgLogDestination.ExtraTagsEntry)
    - [MachineStatusSpec](#talos.resource.definitions.runtime.MachineStatusSpec)
    - [MachineStatusStatus](#talos.resource.definitions.runtime.MachineStatusStatus)
    - [MaintenanceServiceConfigSpec](#talos.resource.definitions.runtime.MaintenanceServiceConfigSpec)
    - [MetaKeySpec](#talos.resource.definitions.runtime.MetaKeySpec)
    - [MetaLoadedSpec](#talos.resource.definitions.runtime.MetaLoadedSpec)
    - [MountStatusSpec](#talos.resource.definitions.runtime.MountStatusSpec)
    - [OOMActionSpec](#talos.resource.definitions.runtime.OOMActionSpec)
    - [PlatformMetadataSpec](#talos.resource.definitions.runtime.PlatformMetadataSpec)
    - [PlatformMetadataSpec.TagsEntry](#talos.resource.definitions.runtime.PlatformMetadataSpec.TagsEntry)
    - [SBOMItemSpec](#talos.resource.definitions.runtime.SBOMItemSpec)
    - [SecurityStateSpec](#talos.resource.definitions.runtime.SecurityStateSpec)
    - [ServicePIDSpec](#talos.resource.definitions.runtime.ServicePIDSpec)
    - [TrustdServiceConfigSpec](#talos.resource.definitions.runtime.TrustdServiceConfigSpec)
    - [UnattendedInstallStatusSpec](#talos.resource.definitions.runtime.UnattendedInstallStatusSpec)
    - [UniqueMachineTokenSpec](#talos.resource.definitions.runtime.UniqueMachineTokenSpec)
    - [UnmetCondition](#talos.resource.definitions.runtime.UnmetCondition)
    - [VersionSpec](#talos.resource.definitions.runtime.VersionSpec)
    - [WatchdogTimerConfigSpec](#talos.resource.definitions.runtime.WatchdogTimerConfigSpec)
    - [WatchdogTimerStatusSpec](#talos.resource.definitions.runtime.WatchdogTimerStatusSpec)
    - [WorkloadMemorySpecSpec](#talos.resource.definitions.runtime.WorkloadMemorySpecSpec)
  
- [resource/definitions/network/network.proto](#resource/definitions/network/network.proto)
    - [AddressSpecSpec](#talos.resource.definitions.network.AddressSpecSpec)
    - [AddressStatusSpec](#talos.resource.definitions.network.AddressStatusSpec)
    - [BGPBFDConfigSpec](#talos.resource.definitions.network.BGPBFDConfigSpec)
    - [BGPGracefulRestartConfigSpec](#talos.resource.definitions.network.BGPGracefulRestartConfigSpec)
    - [BGPImportRouteSpec](#talos.resource.definitions.network.BGPImportRouteSpec)
    - [BGPInstanceConfigSpec](#talos.resource.definitions.network.BGPInstanceConfigSpec)
    - [BGPNeighborConfigSpec](#talos.resource.definitions.network.BGPNeighborConfigSpec)
    - [BGPPeerStatusSpec](#talos.resource.definitions.network.BGPPeerStatusSpec)
    - [BondMasterSpec](#talos.resource.definitions.network.BondMasterSpec)
    - [BondSlave](#talos.resource.definitions.network.BondSlave)
    - [BridgeMasterSpec](#talos.resource.definitions.network.BridgeMasterSpec)
    - [BridgeSlave](#talos.resource.definitions.network.BridgeSlave)
    - [BridgeVLANSpec](#talos.resource.definitions.network.BridgeVLANSpec)
    - [ClientIdentifierSpec](#talos.resource.definitions.network.ClientIdentifierSpec)
    - [DHCP4OperatorSpec](#talos.resource.definitions.network.DHCP4OperatorSpec)
    - [DHCP6OperatorSpec](#talos.resource.definitions.network.DHCP6OperatorSpec)
    - [DNSResolveCacheSpec](#talos.resource.definitions.network.DNSResolveCacheSpec)
    - [EthernetChannelsSpec](#talos.resource.definitions.network.EthernetChannelsSpec)
    - [EthernetChannelsStatus](#talos.resource.definitions.network.EthernetChannelsStatus)
    - [EthernetFeatureStatus](#talos.resource.definitions.network.EthernetFeatureStatus)
    - [EthernetFlowControlSpec](#talos.resource.definitions.network.EthernetFlowControlSpec)
    - [EthernetFlowControlStatus](#talos.resource.definitions.network.EthernetFlowControlStatus)
    - [EthernetRingsSpec](#talos.resource.definitions.network.EthernetRingsSpec)
    - [EthernetRingsStatus](#talos.resource.definitions.network.EthernetRingsStatus)
    - [EthernetSpecSpec](#talos.resource.definitions.network.EthernetSpecSpec)
    - [EthernetSpecSpec.FeaturesEntry](#talos.resource.definitions.network.EthernetSpecSpec.FeaturesEntry)
    - [EthernetStatusSpec](#talos.resource.definitions.network.EthernetStatusSpec)
    - [HTTPProbeSpec](#talos.resource.definitions.network.HTTPProbeSpec)
    - [HardwareAddrSpec](#talos.resource.definitions.network.HardwareAddrSpec)
    - [HostDNSConfigSpec](#talos.resource.definitions.network.HostDNSConfigSpec)
    - [HostnameSpecSpec](#talos.resource.definitions.network.HostnameSpecSpec)
    - [HostnameStatusSpec](#talos.resource.definitions.network.HostnameStatusSpec)
    - [LLDPNeighborSpec](#talos.resource.definitions.network.LLDPNeighborSpec)
    - [LLDPNeighborStatusSpec](#talos.resource.definitions.network.LLDPNeighborStatusSpec)
    - [LLDPOperatorSpec](#talos.resource.definitions.network.LLDPOperatorSpec)
    - [LLDPVLANSpec](#talos.resource.definitions.network.LLDPVLANSpec)
    - [LinkAliasSpecSpec](#talos.resource.definitions.network.LinkAliasSpecSpec)
    - [LinkRefreshSpec](#talos.resource.definitions.network.LinkRefreshSpec)
    - [LinkSpecSpec](#talos.resource.definitions.network.LinkSpecSpec)
    - [LinkStatusSpec](#talos.resource.definitions.network.LinkStatusSpec)
    - [MacVLANSpec](#talos.resource.definitions.network.MacVLANSpec)
    - [NameServerSpec](#talos.resource.definitions.network.NameServerSpec)
    - [NfTablesAddressMatch](#talos.resource.definitions.network.NfTablesAddressMatch)
    - [NfTablesChainSpec](#talos.resource.definitions.network.NfTablesChainSpec)
    - [NfTablesClampMSS](#talos.resource.definitions.network.NfTablesClampMSS)
    - [NfTablesConntrackStateMatch](#talos.resource.definitions.network.NfTablesConntrackStateMatch)
    - [NfTablesHopLimitMatch](#talos.resource.definitions.network.NfTablesHopLimitMatch)
    - [NfTablesICMPTypeMatch](#talos.resource.definitions.network.NfTablesICMPTypeMatch)
    - [NfTablesIfNameMatch](#talos.resource.definitions.network.NfTablesIfNameMatch)
    - [NfTablesLayer4Match](#talos.resource.definitions.network.NfTablesLayer4Match)
    - [NfTablesLimitMatch](#talos.resource.definitions.network.NfTablesLimitMatch)
    - [NfTablesMark](#talos.resource.definitions.network.NfTablesMark)
    - [NfTablesPortMatch](#talos.resource.definitions.network.NfTablesPortMatch)
    - [NfTablesRule](#talos.resource.definitions.network.NfTablesRule)
    - [NodeAddressFilterSpec](#talos.resource.definitions.network.NodeAddressFilterSpec)
    - [NodeAddressSortAlgorithmSpec](#talos.resource.definitions.network.NodeAddressSortAlgorithmSpec)
    - [NodeAddressSpec](#talos.resource.definitions.network.NodeAddressSpec)
    - [OperatorSpecSpec](#talos.resource.definitions.network.OperatorSpecSpec)
    - [PlatformConfigSpec](#talos.resource.definitions.network.PlatformConfigSpec)
    - [PortRange](#talos.resource.definitions.network.PortRange)
    - [ProbeSpecSpec](#talos.resource.definitions.network.ProbeSpecSpec)
    - [ProbeStatusSpec](#talos.resource.definitions.network.ProbeStatusSpec)
    - [ResolverSpecSpec](#talos.resource.definitions.network.ResolverSpecSpec)
    - [ResolverStatusSpec](#talos.resource.definitions.network.ResolverStatusSpec)
    - [RouteNextHop](#talos.resource.definitions.network.RouteNextHop)
    - [RouteSpecSpec](#talos.resource.definitions.network.RouteSpecSpec)
    - [RouteStatusSpec](#talos.resource.definitions.network.RouteStatusSpec)
    - [RoutingRuleSpecSpec](#talos.resource.definitions.network.RoutingRuleSpecSpec)
    - [RoutingRuleStatusSpec](#talos.resource.definitions.network.RoutingRuleStatusSpec)
    - [STPSpec](#talos.resource.definitions.network.STPSpec)
    - [StaticHostSpec](#talos.resource.definitions.network.StaticHostSpec)
    - [StatusSpec](#talos.resource.definitions.network.StatusSpec)
    - [TCPProbeSpec](#talos.resource.definitions.network.TCPProbeSpec)
    - [TimeServerSpecSpec](#talos.resource.definitions.network.TimeServerSpecSpec)
    - [TimeServerStatusSpec](#talos.resource.definitions.network.TimeServerStatusSpec)
    - [VIPEquinixMetalSpec](#talos.resource.definitions.network.VIPEquinixMetalSpec)
    - [VIPHCloudSpec](#talos.resource.definitions.network.VIPHCloudSpec)
    - [VIPOperatorSpec](#talos.resource.definitions.network.VIPOperatorSpec)
    - [VLANSpec](#talos.resource.definitions.network.VLANSpec)
    - [VRFMasterSpec](#talos.resource.definitions.network.VRFMasterSpec)
    - [VRFSlave](#talos.resource.definitions.network.VRFSlave)
    - [VXLANSpec](#talos.resource.definitions.network.VXLANSpec)
    - [VethSpec](#talos.resource.definitions.network.VethSpec)
    - [WireguardPeer](#talos.resource.definitions.network.WireguardPeer)
    - [WireguardSpec](#talos.resource.definitions.network.WireguardSpec)
  
- [resource/definitions/perf/perf.proto](#resource/definitions/perf/perf.proto)
    - [CPUSpec](#talos.resource.definitions.perf.CPUSpec)
    - [CPUStat](#talos.resource.definitions.perf.CPUStat)
    - [MemorySpec](#talos.resource.definitions.perf.MemorySpec)
  
- [resource/definitions/secrets/secrets.proto](#resource/definitions/secrets/secrets.proto)
    - [APICertsSpec](#talos.resource.definitions.secrets.APICertsSpec)
    - [CertSANSpec](#talos.resource.definitions.secrets.CertSANSpec)
    - [EncryptionSaltSpec](#talos.resource.definitions.secrets.EncryptionSaltSpec)
    - [EtcdCertsSpec](#talos.resource.definitions.secrets.EtcdCertsSpec)
    - [EtcdRootSpec](#talos.resource.definitions.secrets.EtcdRootSpec)
    - [KubeletSpec](#talos.resource.definitions.secrets.KubeletSpec)
    - [KubernetesCertsSpec](#talos.resource.definitions.secrets.KubernetesCertsSpec)
    - [KubernetesDynamicCertsSpec](#talos.resource.definitions.secrets.KubernetesDynamicCertsSpec)
    - [KubernetesRootSpec](#talos.resource.definitions.secrets.KubernetesRootSpec)
    - [MaintenanceRootSpec](#talos.resource.definitions.secrets.MaintenanceRootSpec)
    - [OSRootSpec](#talos.resource.definitions.secrets.OSRootSpec)
    - [TrustdCertsSpec](#talos.resource.definitions.secrets.TrustdCertsSpec)
  
- [resource/definitions/security/security.proto](#resource/definitions/security/security.proto)
    - [ImageKeylessVerifierSpec](#talos.resource.definitions.security.ImageKeylessVerifierSpec)
    - [ImagePublicKeyVerifierSpec](#talos.resource.definitions.security.ImagePublicKeyVerifierSpec)
    - [ImageVerificationRuleSpec](#talos.resource.definitions.security.ImageVerificationRuleSpec)
    - [TUFTrustedRootSpec](#talos.resource.definitions.security.TUFTrustedRootSpec)
  
- [resource/definitions/siderolink/siderolink.proto](#resource/definitions/siderolink/siderolink.proto)
    - [ConfigSpec](#talos.resource.definitions.siderolink.ConfigSpec)
    - [ProvisionStatusSpec](#talos.resource.definitions.siderolink.ProvisionStatusSpec)
    - [StatusSpec](#talos.resource.definitions.siderolink.StatusSpec)
    - [TunnelSpec](#talos.resource.definitions.siderolink.TunnelSpec)
  
- [resource/definitions/storage/storage.proto](#resource/definitions/storage/storage.proto)
    - [LVMLogicalVolumeSpecSpec](#talos.resource.definitions.storage.LVMLogicalVolumeSpecSpec)
    - [LVMLogicalVolumeStatusSpec](#talos.resource.definitions.storage.LVMLogicalVolumeStatusSpec)
    - [LVMPhysicalVolumeSpecSpec](#talos.resource.definitions.storage.LVMPhysicalVolumeSpecSpec)
    - [LVMPhysicalVolumeStatusSpec](#talos.resource.definitions.storage.LVMPhysicalVolumeStatusSpec)
    - [LVMRefreshRequestSpec](#talos.resource.definitions.storage.LVMRefreshRequestSpec)
    - [LVMValidationErrorSpec](#talos.resource.definitions.storage.LVMValidationErrorSpec)
    - [LVMVolumeGroupSpecSpec](#talos.resource.definitions.storage.LVMVolumeGroupSpecSpec)
    - [LVMVolumeGroupStatusSpec](#talos.resource.definitions.storage.LVMVolumeGroupStatusSpec)
    - [MDArraySpecSpec](#talos.resource.definitions.storage.MDArraySpecSpec)
    - [MDArrayStatusSpec](#talos.resource.definitions.storage.MDArrayStatusSpec)
    - [MDRefreshRequestSpec](#talos.resource.definitions.storage.MDRefreshRequestSpec)
    - [StoragePoolSpecSpec](#talos.resource.definitions.storage.StoragePoolSpecSpec)
    - [StoragePoolStatusSpec](#talos.resource.definitions.storage.StoragePoolStatusSpec)
    - [StoragePoolVolumeCopySpec](#talos.resource.definitions.storage.StoragePoolVolumeCopySpec)
    - [StoragePoolVolumeCopyStatusSpec](#talos.resource.definitions.storage.StoragePoolVolumeCopyStatusSpec)
    - [StoragePoolVolumeSpecSpec](#talos.resource.definitions.storage.StoragePoolVolumeSpecSpec)
    - [StoragePoolVolumeStatusSpec](#talos.resource.definitions.storage.StoragePoolVolumeStatusSpec)
  
- [resource/definitions/time/time.proto](#resource/definitions/time/time.proto)
    - [AdjtimeStatusSpec](#talos.resource.definitions.time.AdjtimeStatusSpec)
    - [NTPStatusSpec](#talos.resource.definitions.time.NTPStatusSpec)
    - [StatusSpec](#talos.resource.definitions.time.StatusSpec)
  
- [resource/definitions/v1alpha1/v1alpha1.proto](#resource/definitions/v1alpha1/v1alpha1.proto)
    - [ServiceSpec](#talos.resource.definitions.v1alpha1.ServiceSpec)
  
- [resource/network/device_config.proto](#resource/network/device_config.proto)
    - [DeviceConfigSpecSpec](#resource.network.DeviceConfigSpecSpec)
  
- [security/security.proto](#security/security.proto)
    - [CertificateRequest](#securityapi.CertificateRequest)
    - [CertificateResponse](#securityapi.CertificateResponse)
  
    - [SecurityService](#securityapi.SecurityService)
  
- [signer/signer.proto](#signer/signer.proto)
    - [CertificateResponse](#signerapi.CertificateResponse)
    - [PublicKeyResponse](#signerapi.PublicKeyResponse)
    - [SignRequest](#signerapi.SignRequest)
    - [SignResponse](#signerapi.SignResponse)
  
    - [Hash](#signerapi.Hash)
    - [Scheme](#signerapi.Scheme)
  
    - [SignerService](#signerapi.SignerService)
  
- [storage/storage.proto](#storage/storage.proto)
    - [BlockDeviceWipe](#storage.BlockDeviceWipe)
    - [BlockDeviceWipeDescriptor](#storage.BlockDeviceWipeDescriptor)
    - [BlockDeviceWipeRequest](#storage.BlockDeviceWipeRequest)
    - [BlockDeviceWipeResponse](#storage.BlockDeviceWipeResponse)
    - [Disk](#storage.Disk)
    - [Disks](#storage.Disks)
    - [DisksResponse](#storage.DisksResponse)
  
    - [BlockDeviceWipeDescriptor.Method](#storage.BlockDeviceWipeDescriptor.Method)
    - [Disk.DiskType](#storage.Disk.DiskType)
  
    - [StorageService](#storage.StorageService)
  
- [time/time.proto](#time/time.proto)
    - [Time](#time.Time)
    - [TimeRequest](#time.TimeRequest)
    - [TimeResponse](#time.TimeResponse)
  
    - [TimeService](#time.TimeService)
  
- [Scalar Value Types](#scalar-value-types)



<a name="common/common.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## common/common.proto



<a name="common.ContainerdInstance"></a>

### ContainerdInstance



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| driver | [ContainerDriver](#common.ContainerDriver) |  | Containerd instance to use. |
| namespace | [ContainerdNamespace](#common.ContainerdNamespace) |  | Containerd namespace to use. |






<a name="common.Data"></a>

### Data



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [Metadata](#common.Metadata) |  |  |
| bytes | [bytes](#bytes) |  |  |






<a name="common.DataResponse"></a>

### DataResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Data](#common.Data) | repeated |  |






<a name="common.Empty"></a>

### Empty



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [Metadata](#common.Metadata) |  |  |






<a name="common.EmptyResponse"></a>

### EmptyResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Empty](#common.Empty) | repeated |  |






<a name="common.Error"></a>

### Error



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| code | [Code](#common.Code) |  |  |
| message | [string](#string) |  |  |
| details | [google.protobuf.Any](#google.protobuf.Any) | repeated |  |







<a name="common.NetIP"></a>

### NetIP



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ip | [bytes](#bytes) |  |  |






<a name="common.NetIPPort"></a>

### NetIPPort



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ip | [bytes](#bytes) |  |  |
| port | [int32](#int32) |  |  |






<a name="common.NetIPPrefix"></a>

### NetIPPrefix



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ip | [bytes](#bytes) |  |  |
| prefix_length | [int32](#int32) |  |  |






<a name="common.PEMEncodedCertificate"></a>

### PEMEncodedCertificate



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| crt | [bytes](#bytes) |  |  |






<a name="common.PEMEncodedCertificateAndKey"></a>

### PEMEncodedCertificateAndKey



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| crt | [bytes](#bytes) |  |  |
| key | [bytes](#bytes) |  |  |






<a name="common.PEMEncodedKey"></a>

### PEMEncodedKey



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [bytes](#bytes) |  |  |






<a name="common.URL"></a>

### URL



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| full_path | [string](#string) |  |  |





 <!-- end messages -->


<a name="common.Code"></a>

### Code


| Name | Number | Description |
| ---- | ------ | ----------- |
| FATAL | 0 |  |
| LOCKED | 1 |  |
| CANCELED | 2 |  |



<a name="common.ContainerDriver"></a>

### ContainerDriver


| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINERD | 0 |  |
| CRI | 1 |  |



<a name="common.ContainerdNamespace"></a>

### ContainerdNamespace


| Name | Number | Description |
| ---- | ------ | ----------- |
| NS_UNKNOWN | 0 |  |
| NS_SYSTEM | 1 |  |
| NS_CRI | 2 |  |
| NS_TALOSCONTAINERS | 3 | NS_TALOSCONTAINERS is the namespace for containers declared via a ContainerConfig document. |


 <!-- end enums -->


<a name="common/common.proto-extensions"></a>

### File-level Extensions
| Extension | Type | Base | Number | Description |
| --------- | ---- | ---- | ------ | ----------- |
| remove_deprecated_enum | string | .google.protobuf.EnumOptions | 93117 | Indicates the Talos version when this deprecated enum will be removed from API. |
| remove_deprecated_enum_value | string | .google.protobuf.EnumValueOptions | 93117 | Indicates the Talos version when this deprecated enum value will be removed from API. |
| remove_deprecated_field | string | .google.protobuf.FieldOptions | 93117 | Indicates the Talos version when this deprecated filed will be removed from API. |
| remove_deprecated_message | string | .google.protobuf.MessageOptions | 93117 | Indicates the Talos version when this deprecated message will be removed from API. |
| remove_deprecated_method | string | .google.protobuf.MethodOptions | 93117 | Indicates the Talos version when this deprecated method will be removed from API. |
| remove_deprecated_service | string | .google.protobuf.ServiceOptions | 93117 | Indicates the Talos version when this deprecated service will be removed from API. |

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="cluster/cluster.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## cluster/cluster.proto



<a name="cluster.ClusterInfo"></a>

### ClusterInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| control_plane_nodes | [string](#string) | repeated |  |
| worker_nodes | [string](#string) | repeated |  |
| force_endpoint | [string](#string) |  |  |






<a name="cluster.HealthCheckProgress"></a>

### HealthCheckProgress



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| message | [string](#string) |  |  |






<a name="cluster.HealthCheckRequest"></a>

### HealthCheckRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| wait_timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| cluster_info | [ClusterInfo](#cluster.ClusterInfo) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="cluster.ClusterService"></a>

### ClusterService
The cluster service definition.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| HealthCheck | [HealthCheckRequest](#cluster.HealthCheckRequest) | [HealthCheckProgress](#cluster.HealthCheckProgress) stream |  |

 <!-- end services -->



<a name="inspect/inspect.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## inspect/inspect.proto



<a name="inspect.ControllerDependencyEdge"></a>

### ControllerDependencyEdge



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| controller_name | [string](#string) |  |  |
| edge_type | [DependencyEdgeType](#inspect.DependencyEdgeType) |  |  |
| resource_namespace | [string](#string) |  |  |
| resource_type | [string](#string) |  |  |
| resource_id | [string](#string) |  |  |






<a name="inspect.ControllerRuntimeDependenciesResponse"></a>

### ControllerRuntimeDependenciesResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ControllerRuntimeDependency](#inspect.ControllerRuntimeDependency) | repeated |  |






<a name="inspect.ControllerRuntimeDependency"></a>

### ControllerRuntimeDependency
The ControllerRuntimeDependency message contains the graph of controller-resource dependencies.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| edges | [ControllerDependencyEdge](#inspect.ControllerDependencyEdge) | repeated |  |





 <!-- end messages -->


<a name="inspect.DependencyEdgeType"></a>

### DependencyEdgeType


| Name | Number | Description |
| ---- | ------ | ----------- |
| OUTPUT_EXCLUSIVE | 0 |  |
| OUTPUT_SHARED | 3 |  |
| INPUT_STRONG | 1 |  |
| INPUT_WEAK | 2 |  |
| INPUT_DESTROY_READY | 4 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="inspect.InspectService"></a>

### InspectService
The inspect service definition.

InspectService provides auxiliary API to inspect OS internals.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| ControllerRuntimeDependencies | [.google.protobuf.Empty](#google.protobuf.Empty) | [ControllerRuntimeDependenciesResponse](#inspect.ControllerRuntimeDependenciesResponse) |  |

 <!-- end services -->



<a name="machine/contentlibrary.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/contentlibrary.proto



<a name="machine.ContentLibraryServiceDeleteRequest"></a>

### ContentLibraryServiceDeleteRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| library_id | [string](#string) |  | ID of the content library to delete from. |
| name | [string](#string) |  | Remove only this name, retaining the immutable object. |
| sha256 | [string](#string) |  | Remove the object identified by "sha256:<hex>". |
| force | [bool](#bool) |  | Remove all symlinks to the selected object before deleting it. Valid only with a sha256 target; otherwise existing links prevent deletion. |






<a name="machine.ContentLibraryServiceDeleteResponse"></a>

### ContentLibraryServiceDeleteResponse







<a name="machine.ContentLibraryServiceListRequest"></a>

### ContentLibraryServiceListRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| library_id | [string](#string) |  | ID of the content library to list. |






<a name="machine.ContentLibraryServiceListResponse"></a>

### ContentLibraryServiceListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sha256 | [string](#string) |  | Canonical immutable object identity. |
| size | [uint64](#uint64) |  | Size of the object in bytes. |
| names | [string](#string) | repeated | Sorted aliases referring to this object (may be empty). |






<a name="machine.ContentLibraryServiceUploadDigests"></a>

### ContentLibraryServiceUploadDigests
ContentLibraryServiceUploadDigests are the digests of what an upload carried.

They are computed over everything the node received, under every algorithm the API can verify,
whether or not the contents were stored: they are carried by the response of an upload which
succeeded, and by the details of the error of one which completed and was then refused.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sha256 | [string](#string) |  | Digest of the contents, as "sha256:<hex>". |






<a name="machine.ContentLibraryServiceUploadInfo"></a>

### ContentLibraryServiceUploadInfo
ContentLibraryServiceUploadInfo is the metadata of an upload.

It is sent as the first message of the Upload stream.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| library_id | [string](#string) |  | ID of the content library to upload to. |
| name | [string](#string) |  | Name of the file within the library. |
| digest | [string](#string) |  | Expected digest of the contents, as "sha256:<hex>".<br><br>Optional: when it is set, the upload is rejected unless the contents hash to it. |






<a name="machine.ContentLibraryServiceUploadRequest"></a>

### ContentLibraryServiceUploadRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| info | [ContentLibraryServiceUploadInfo](#machine.ContentLibraryServiceUploadInfo) |  | Metadata of the upload, sent as the first message. |
| chunk | [common.Data](#common.Data) |  | Chunk of the file contents. |






<a name="machine.ContentLibraryServiceUploadResponse"></a>

### ContentLibraryServiceUploadResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the uploaded file. |
| size | [uint64](#uint64) |  | Size of the uploaded file in bytes. |
| digests | [ContentLibraryServiceUploadDigests](#machine.ContentLibraryServiceUploadDigests) |  | Digests of the contents stored. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.ContentLibraryService"></a>

### ContentLibraryService
The ContentLibraryService manages the contents of content libraries.

Content libraries store virtual machine images; they are declared with the
ContentLibraryConfig document and backed by a volume.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| List | [ContentLibraryServiceListRequest](#machine.ContentLibraryServiceListRequest) | [ContentLibraryServiceListResponse](#machine.ContentLibraryServiceListResponse) stream | One SHA256 object and the names currently attached to it. |
| Upload | [ContentLibraryServiceUploadRequest](#machine.ContentLibraryServiceUploadRequest) stream | [ContentLibraryServiceUploadResponse](#machine.ContentLibraryServiceUploadResponse) | Upload a file to a content library. |
| Delete | [ContentLibraryServiceDeleteRequest](#machine.ContentLibraryServiceDeleteRequest) | [ContentLibraryServiceDeleteResponse](#machine.ContentLibraryServiceDeleteResponse) | Delete removes an alias or explicitly deletes a SHA256 object. Object deletion refuses existing aliases unless force is set. |

 <!-- end services -->



<a name="machine/debug.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/debug.proto



<a name="machine.DebugContainerRunRequest"></a>

### DebugContainerRunRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| spec | [DebugContainerRunRequestSpec](#machine.DebugContainerRunRequestSpec) |  | 1. send the container spec |
| stdin_data | [bytes](#bytes) |  | 2. send either of the three below to interact with the running container |
| signal | [int32](#int32) |  |  |
| term_resize | [DebugContainerTerminalResize](#machine.DebugContainerTerminalResize) |  |  |






<a name="machine.DebugContainerRunRequestSpec"></a>

### DebugContainerRunRequestSpec



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  |  |
| image_name | [string](#string) |  |  |
| args | [string](#string) | repeated |  |
| env | [DebugContainerRunRequestSpec.EnvEntry](#machine.DebugContainerRunRequestSpec.EnvEntry) | repeated |  |
| profile | [DebugContainerRunRequestSpec.Profile](#machine.DebugContainerRunRequestSpec.Profile) |  |  |
| tty | [bool](#bool) |  |  |






<a name="machine.DebugContainerRunRequestSpec.EnvEntry"></a>

### DebugContainerRunRequestSpec.EnvEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="machine.DebugContainerRunResponse"></a>

### DebugContainerRunResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| stdout_data | [bytes](#bytes) |  |  |
| exit_code | [int32](#int32) |  |  |






<a name="machine.DebugContainerTerminalResize"></a>

### DebugContainerTerminalResize



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| width | [int32](#int32) |  |  |
| height | [int32](#int32) |  |  |





 <!-- end messages -->


<a name="machine.DebugContainerRunRequestSpec.Profile"></a>

### DebugContainerRunRequestSpec.Profile


| Name | Number | Description |
| ---- | ------ | ----------- |
| PROFILE_UNSPECIFIED | 0 |  |
| PROFILE_PRIVILEGED | 1 |  |
| PROFILE_HOST_NS | 2 | PROFILE_HOST_NS forks the host mount namespace, overlays image tools at /nix, and runs the shell directly on the host rootfs without nsenter. |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.DebugService"></a>

### DebugService
DebugService provides debugging and inspection capabilities for a Talos node.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| ContainerRun | [DebugContainerRunRequest](#machine.DebugContainerRunRequest) stream | [DebugContainerRunResponse](#machine.DebugContainerRunResponse) stream | ContainerRun runs a debug container, attaches to it, and streams I/O. |

 <!-- end services -->



<a name="machine/hypervisor.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/hypervisor.proto



<a name="machine.ConsoleAttach"></a>

### ConsoleAttach



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |






<a name="machine.ConsoleRequest"></a>

### ConsoleRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| attach | [ConsoleAttach](#machine.ConsoleAttach) |  |  |
| stdin_data | [bytes](#bytes) |  |  |






<a name="machine.ConsoleResponse"></a>

### ConsoleResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| stdout_data | [bytes](#bytes) |  |  |






<a name="machine.VNCAttach"></a>

### VNCAttach



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |






<a name="machine.VNCRequest"></a>

### VNCRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| attach | [VNCAttach](#machine.VNCAttach) |  |  |
| data | [bytes](#bytes) |  |  |






<a name="machine.VNCResponse"></a>

### VNCResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [bytes](#bytes) |  |  |






<a name="machine.VirtualMachineRebootRequest"></a>

### VirtualMachineRebootRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the virtual machine, which must be running. |
| force | [bool](#bool) |  | Destroy the domain instead of asking the guest to restart itself.<br><br>Unset asks the guest, so pulling the plug on it is something a caller opts into. |






<a name="machine.VirtualMachineRebootResponse"></a>

### VirtualMachineRebootResponse







<a name="machine.VirtualMachineScreenshotRequest"></a>

### VirtualMachineScreenshotRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the virtual machine, which must be running. |
| max_width | [uint32](#uint32) |  | Maximum width of the image in pixels, or 0 for no bound. The image is scaled down to fit within max_width × max_height, keeping its aspect ratio. It is never enlarged: an image which already fits is returned at its native resolution. |
| max_height | [uint32](#uint32) |  | Maximum height of the image in pixels, or 0 for no bound. See max_width. |






<a name="machine.VirtualMachineStartRequest"></a>

### VirtualMachineStartRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the virtual machine, identified by its VirtualMachineSpec resource. |






<a name="machine.VirtualMachineStartResponse"></a>

### VirtualMachineStartResponse







<a name="machine.VirtualMachineStopRequest"></a>

### VirtualMachineStopRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the virtual machine, identified by its VirtualMachineSpec resource. |
| force | [bool](#bool) |  | Destroy the domain instead of asking the guest to power itself off.<br><br>Unset asks the guest, so pulling the plug on it is something a caller opts into. |






<a name="machine.VirtualMachineStopResponse"></a>

### VirtualMachineStopResponse






 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.HypervisorService"></a>

### HypervisorService
HypervisorService exposes virtual machine APIs.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| ConsoleStream | [ConsoleRequest](#machine.ConsoleRequest) stream | [ConsoleResponse](#machine.ConsoleResponse) stream | ConsoleStream attaches exclusively to one managed VM's live serial console. The first request must be an attach with a nonempty name; subsequent requests must contain stdin_data, at most 64 KiB per frame. Bytes pass through unchanged. Client input EOF (half-close), cancellation, or guest EOF detaches the session. Only live output is sent: there is no replay, persistent log, or resize support. |
| VNCStream | [VNCRequest](#machine.VNCRequest) stream | [VNCResponse](#machine.VNCResponse) stream | VNCStream attaches exclusively to one managed VM's live VNC endpoint. The first request must attach a nonempty name; subsequent requests contain opaque data, at most 64 KiB per frame. RFB negotiation is end-to-end. Input EOF, cancellation, or guest EOF detaches; serial attachment is separate. |
| Start | [VirtualMachineStartRequest](#machine.VirtualMachineStartRequest) | [VirtualMachineStartResponse](#machine.VirtualMachineStartResponse) | Start temporarily overrides a virtual machine's power state to running for the current host boot. The machine configuration is unchanged; a host reboot drops the override. |
| Stop | [VirtualMachineStopRequest](#machine.VirtualMachineStopRequest) | [VirtualMachineStopResponse](#machine.VirtualMachineStopResponse) | Stop temporarily overrides a virtual machine's power state to stopped for the current host boot. The machine configuration is unchanged; a host reboot drops the override. |
| Reboot | [VirtualMachineRebootRequest](#machine.VirtualMachineRebootRequest) | [VirtualMachineRebootResponse](#machine.VirtualMachineRebootResponse) | Reboot restarts a running virtual machine, leaving the machine configuration alone. |
| Screenshot | [VirtualMachineScreenshotRequest](#machine.VirtualMachineScreenshotRequest) | [.common.Data](#common.Data) stream | Screenshot captures the current display of a running virtual machine. The image is PNG, streamed in chunks. It is at the guest's native resolution, unless the request bounds its size, in which case it is scaled down to fit, keeping its aspect ratio. An error after the first chunk aborts the stream, and the received data must be discarded. |

 <!-- end services -->



<a name="machine/image.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/image.proto



<a name="machine.ImageServiceCredentials"></a>

### ImageServiceCredentials



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host | [string](#string) |  | Host of the registry (e.g. "docker.io"). |
| username | [string](#string) |  | Username for the registry. |
| password | [string](#string) |  | Password (token) for the registry. |






<a name="machine.ImageServiceImportRequest"></a>

### ImageServiceImportRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  | Containerd instance to use. |
| image_chunk | [common.Data](#common.Data) |  | Chunk of the image tarball. |






<a name="machine.ImageServiceImportResponse"></a>

### ImageServiceImportResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the imported image. |






<a name="machine.ImageServiceListRequest"></a>

### ImageServiceListRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  |  |






<a name="machine.ImageServiceListResponse"></a>

### ImageServiceListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| digest | [string](#string) |  |  |
| size | [int64](#int64) |  |  |
| created_at | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |
| labels | [ImageServiceListResponse.LabelsEntry](#machine.ImageServiceListResponse.LabelsEntry) | repeated |  |






<a name="machine.ImageServiceListResponse.LabelsEntry"></a>

### ImageServiceListResponse.LabelsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="machine.ImageServicePullLayerProgress"></a>

### ImageServicePullLayerProgress



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| status | [ImageServicePullLayerProgress.Status](#machine.ImageServicePullLayerProgress.Status) |  |  |
| elapsed | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| offset | [int64](#int64) |  |  |
| total | [int64](#int64) |  |  |






<a name="machine.ImageServicePullProgress"></a>

### ImageServicePullProgress



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| layer_id | [string](#string) |  |  |
| progress | [ImageServicePullLayerProgress](#machine.ImageServicePullLayerProgress) |  |  |






<a name="machine.ImageServicePullRequest"></a>

### ImageServicePullRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  |  |
| image_ref | [string](#string) |  | Image reference to pull. |






<a name="machine.ImageServicePullResponse"></a>

### ImageServicePullResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the pulled image (when done). |
| pull_progress | [ImageServicePullProgress](#machine.ImageServicePullProgress) |  | Progress of the image pull (intermediate updates). |






<a name="machine.ImageServiceRemoveRequest"></a>

### ImageServiceRemoveRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  |  |
| image_ref | [string](#string) |  | Image reference to remove. |






<a name="machine.ImageServiceVerifyRequest"></a>

### ImageServiceVerifyRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image_ref | [string](#string) |  | Image reference to verify.<br><br>The image reference could be either in: * the digest form (e.g. "docker.io/library/nginx@sha256:abc123...") to ensure that the exact image is verified. * the tag form (e.g. "docker.io/library/nginx:latest") to verify the image currently pointed by the tag, and the resolved digested will be returned in the response.<br><br>Any other format will cause the error. |
| credentials | [ImageServiceCredentials](#machine.ImageServiceCredentials) |  | Authentication credentials for the registry (if needed).<br><br>By default Talos will use configured auth, but additional image pull secret can be submitted here. |






<a name="machine.ImageServiceVerifyResponse"></a>

### ImageServiceVerifyResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| verified | [bool](#bool) |  | Was the image verified: if it didn't match any verify rule, false will be returned. If the image matched the rule, but the verification failed, an error will be returned. |
| message | [string](#string) |  | Free-form verification result message, e.g. with details about the matched rule and how the image was verified. |
| digested_image_ref | [string](#string) |  | The pinned image reference with resolved digest that was verified (e.g. "docker.io/library/nginx@sha256:abc123...").<br><br>This is only set if verified=true. |





 <!-- end messages -->


<a name="machine.ImageServicePullLayerProgress.Status"></a>

### ImageServicePullLayerProgress.Status


| Name | Number | Description |
| ---- | ------ | ----------- |
| DOWNLOADING | 0 | Keep this in sync with ImagePullLayerProgress.Status. |
| DOWNLOAD_COMPLETE | 1 |  |
| EXTRACTING | 2 |  |
| EXTRACT_COMPLETE | 3 |  |
| ALREADY_EXISTS | 4 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.ImageService"></a>

### ImageService
The ImageService provides utilities for OCI images.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| List | [ImageServiceListRequest](#machine.ImageServiceListRequest) | [ImageServiceListResponse](#machine.ImageServiceListResponse) stream | List images in the containerd. |
| Pull | [ImageServicePullRequest](#machine.ImageServicePullRequest) | [ImageServicePullResponse](#machine.ImageServicePullResponse) stream | Pull an image into the containerd. |
| Import | [ImageServiceImportRequest](#machine.ImageServiceImportRequest) stream | [ImageServiceImportResponse](#machine.ImageServiceImportResponse) | Import an image from a stream (tarball). |
| Remove | [ImageServiceRemoveRequest](#machine.ImageServiceRemoveRequest) | [.google.protobuf.Empty](#google.protobuf.Empty) | Remove an image from the containerd. |
| Verify | [ImageServiceVerifyRequest](#machine.ImageServiceVerifyRequest) | [ImageServiceVerifyResponse](#machine.ImageServiceVerifyResponse) | Verify an image signature. |

 <!-- end services -->



<a name="machine/lifecycle.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/lifecycle.proto



<a name="machine.InstallArtifactsSource"></a>

### InstallArtifactsSource
InstallArtifactsSource specifies the source of the installation artifacts.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image_name | [string](#string) |  | The reference name of the image, as returned by `talosctl image pull`. |






<a name="machine.InstallDestination"></a>

### InstallDestination
InstallDestination specifies the target for installation.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| disk | [string](#string) |  | The disk to which Talos should be installed, e.g. "/dev/sda". |






<a name="machine.LifecycleServiceInstallProgress"></a>

### LifecycleServiceInstallProgress
LifecycleServiceInstallProgress represents the progress of the installation or upgrade process.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| message | [string](#string) |  | A message indicating the current progress of the installation or upgrade. |
| exit_code | [int32](#int32) |  | An exit code indicating the result of the installation or upgrade process. A non-zero value indicates an error. Server SHOULD NOT respond with error, even if the value is non-zero. It's responsibility of the client to handle the exit code appropriately. |






<a name="machine.LifecycleServiceInstallRequest"></a>

### LifecycleServiceInstallRequest
LifecycleServiceInstallRequest contains the necessary information to perform an installation.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  | The containerd instance to use for pulling the installation artifacts. |
| source | [InstallArtifactsSource](#machine.InstallArtifactsSource) |  | The source of the installation artifacts. |
| destination | [InstallDestination](#machine.InstallDestination) |  | The destination for the installation. |






<a name="machine.LifecycleServiceInstallResponse"></a>

### LifecycleServiceInstallResponse
LifecycleServiceInstallResponse is the response message for the Install RPC, containing progress updates.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| progress | [LifecycleServiceInstallProgress](#machine.LifecycleServiceInstallProgress) |  | The progress of the installation process. |






<a name="machine.LifecycleServiceUpgradeRequest"></a>

### LifecycleServiceUpgradeRequest
LifecycleServiceUpgradeRequest contains the necessary information to perform an upgrade.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| containerd | [common.ContainerdInstance](#common.ContainerdInstance) |  | The containerd instance to use for pulling the installation artifacts. |
| source | [InstallArtifactsSource](#machine.InstallArtifactsSource) |  | The source of the installation artifacts for the upgrade. |






<a name="machine.LifecycleServiceUpgradeResponse"></a>

### LifecycleServiceUpgradeResponse
LifecycleServiceUpgradeResponse is the response message for the Upgrade RPC, containing progress updates.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| progress | [LifecycleServiceInstallProgress](#machine.LifecycleServiceInstallProgress) |  | The progress of the upgrade process. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.LifecycleService"></a>

### LifecycleService
The LifecycleService handles installation and upgrade operations.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Install | [LifecycleServiceInstallRequest](#machine.LifecycleServiceInstallRequest) | [LifecycleServiceInstallResponse](#machine.LifecycleServiceInstallResponse) stream | Install Talos to disk. The RPC should fail if the Talos is already installed on the target disk. |
| Upgrade | [LifecycleServiceUpgradeRequest](#machine.LifecycleServiceUpgradeRequest) | [LifecycleServiceUpgradeResponse](#machine.LifecycleServiceUpgradeResponse) stream | Upgrade Talos to a new version. The RPC should fail if Talos is not already installed on the target disk. |

 <!-- end services -->



<a name="machine/lvm.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/lvm.proto



<a name="machine.LVMServiceLogicalVolumeRemoveRequest"></a>

### LVMServiceLogicalVolumeRemoveRequest
LVMServiceLogicalVolumeRemoveRequest identifies a single LV to remove.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_group | [string](#string) |  | VolumeGroup is the name of the parent VG (e.g. "vg0"). |
| logical_volume | [string](#string) |  | LogicalVolume is the name of the LV to remove (e.g. "lv0"). |






<a name="machine.LVMServicePhysicalVolumeRemoveRequest"></a>

### LVMServicePhysicalVolumeRemoveRequest
LVMServicePhysicalVolumeRemoveRequest identifies a single PV label to wipe.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  | Device is the block device path of the PV (e.g. "/dev/sda1"). |






<a name="machine.LVMServiceVolumeGroupRemoveRequest"></a>

### LVMServiceVolumeGroupRemoveRequest
LVMServiceVolumeGroupRemoveRequest identifies a single VG to remove.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_group | [string](#string) |  | VolumeGroup is the name of the VG to remove (e.g. "vg0"). |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.LVMService"></a>

### LVMService
LVMService manages LVM resources on a Talos node.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| LogicalVolumeRemove | [LVMServiceLogicalVolumeRemoveRequest](#machine.LVMServiceLogicalVolumeRemoveRequest) | [.google.protobuf.Empty](#google.protobuf.Empty) | LogicalVolumeRemove removes an LVM logical volume.<br><br>The LV must not be open (e.g. mounted or in use by another device). |
| VolumeGroupRemove | [LVMServiceVolumeGroupRemoveRequest](#machine.LVMServiceVolumeGroupRemoveRequest) | [.google.protobuf.Empty](#google.protobuf.Empty) | VolumeGroupRemove removes an LVM volume group.<br><br>WARNING: this cascades. Every logical volume inside the group is removed first, then the VG metadata itself. Callers that want fine-grained control should invoke LogicalVolumeRemove per LV before this RPC. The underlying physical volumes keep their LVM labels and must be cleared separately with PhysicalVolumeRemove. |
| PhysicalVolumeRemove | [LVMServicePhysicalVolumeRemoveRequest](#machine.LVMServicePhysicalVolumeRemoveRequest) | [.google.protobuf.Empty](#google.protobuf.Empty) | PhysicalVolumeRemove wipes the LVM label and metadata from a block device.<br><br>The PV must not be part of an active volume group; remove the VG first with VolumeGroupRemove. |

 <!-- end services -->



<a name="machine/machine.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/machine.proto



<a name="machine.AddressEvent"></a>

### AddressEvent
AddressEvent reports node endpoints aggregated from k8s.Endpoints and network.Hostname.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hostname | [string](#string) |  |  |
| addresses | [string](#string) | repeated |  |






<a name="machine.ApplyConfiguration"></a>

### ApplyConfiguration
ApplyConfigurationResponse describes the response to a configuration request.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| warnings | [string](#string) | repeated | Configuration validation warnings. |
| mode | [ApplyConfigurationRequest.Mode](#machine.ApplyConfigurationRequest.Mode) |  | States which mode was actually chosen. |
| mode_details | [string](#string) |  | Human-readable message explaining the result of the apply configuration call. |






<a name="machine.ApplyConfigurationRequest"></a>

### ApplyConfigurationRequest
rpc applyConfiguration
ApplyConfiguration describes a request to assert a new configuration upon a
node.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [bytes](#bytes) |  |  |
| mode | [ApplyConfigurationRequest.Mode](#machine.ApplyConfigurationRequest.Mode) |  |  |
| dry_run | [bool](#bool) |  |  |
| try_mode_timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |






<a name="machine.ApplyConfigurationResponse"></a>

### ApplyConfigurationResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ApplyConfiguration](#machine.ApplyConfiguration) | repeated |  |






<a name="machine.BPFInstruction"></a>

### BPFInstruction



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| op | [uint32](#uint32) |  |  |
| jt | [uint32](#uint32) |  |  |
| jf | [uint32](#uint32) |  |  |
| k | [uint32](#uint32) |  |  |






<a name="machine.Bootstrap"></a>

### Bootstrap
The bootstrap message containing the bootstrap status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.BootstrapRequest"></a>

### BootstrapRequest
rpc Bootstrap


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| recover_etcd | [bool](#bool) |  | Enable etcd recovery from the snapshot. Snapshot should be uploaded before this call via EtcdRecover RPC. |
| recover_skip_hash_check | [bool](#bool) |  | Skip hash check on the snapshot (etcd). Enable this when recovering from data directory copy to skip integrity check. |






<a name="machine.BootstrapResponse"></a>

### BootstrapResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Bootstrap](#machine.Bootstrap) | repeated |  |






<a name="machine.CNIConfig"></a>

### CNIConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| urls | [string](#string) | repeated |  |






<a name="machine.CPUFreqStats"></a>

### CPUFreqStats



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| current_frequency | [uint64](#uint64) |  |  |
| minimum_frequency | [uint64](#uint64) |  |  |
| maximum_frequency | [uint64](#uint64) |  |  |
| governor | [string](#string) |  |  |






<a name="machine.CPUFreqStatsResponse"></a>

### CPUFreqStatsResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [CPUsFreqStats](#machine.CPUsFreqStats) | repeated |  |






<a name="machine.CPUInfo"></a>

### CPUInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| processor | [uint32](#uint32) |  |  |
| vendor_id | [string](#string) |  |  |
| cpu_family | [string](#string) |  |  |
| model | [string](#string) |  |  |
| model_name | [string](#string) |  |  |
| stepping | [string](#string) |  |  |
| microcode | [string](#string) |  |  |
| cpu_mhz | [double](#double) |  |  |
| cache_size | [string](#string) |  |  |
| physical_id | [string](#string) |  |  |
| siblings | [uint32](#uint32) |  |  |
| core_id | [string](#string) |  |  |
| cpu_cores | [uint32](#uint32) |  |  |
| apic_id | [string](#string) |  |  |
| initial_apic_id | [string](#string) |  |  |
| fpu | [string](#string) |  |  |
| fpu_exception | [string](#string) |  |  |
| cpu_id_level | [uint32](#uint32) |  |  |
| wp | [string](#string) |  |  |
| flags | [string](#string) | repeated |  |
| bugs | [string](#string) | repeated |  |
| bogo_mips | [double](#double) |  |  |
| cl_flush_size | [uint32](#uint32) |  |  |
| cache_alignment | [uint32](#uint32) |  |  |
| address_sizes | [string](#string) |  |  |
| power_management | [string](#string) |  |  |






<a name="machine.CPUInfoResponse"></a>

### CPUInfoResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [CPUsInfo](#machine.CPUsInfo) | repeated |  |






<a name="machine.CPUStat"></a>

### CPUStat



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| user | [double](#double) |  |  |
| nice | [double](#double) |  |  |
| system | [double](#double) |  |  |
| idle | [double](#double) |  |  |
| iowait | [double](#double) |  |  |
| irq | [double](#double) |  |  |
| soft_irq | [double](#double) |  |  |
| steal | [double](#double) |  |  |
| guest | [double](#double) |  |  |
| guest_nice | [double](#double) |  |  |






<a name="machine.CPUsFreqStats"></a>

### CPUsFreqStats



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| cpu_freq_stats | [CPUFreqStats](#machine.CPUFreqStats) | repeated |  |






<a name="machine.CPUsInfo"></a>

### CPUsInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| cpu_info | [CPUInfo](#machine.CPUInfo) | repeated |  |






<a name="machine.ClusterConfig"></a>

### ClusterConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| control_plane | [ControlPlaneConfig](#machine.ControlPlaneConfig) |  |  |
| cluster_network | [ClusterNetworkConfig](#machine.ClusterNetworkConfig) |  |  |
| allow_scheduling_on_control_planes | [bool](#bool) |  |  |






<a name="machine.ClusterNetworkConfig"></a>

### ClusterNetworkConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| dns_domain | [string](#string) |  |  |
| cni_config | [CNIConfig](#machine.CNIConfig) |  |  |






<a name="machine.ConfigLoadErrorEvent"></a>

### ConfigLoadErrorEvent
ConfigLoadErrorEvent is reported when the config loading has failed.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| error | [string](#string) |  |  |






<a name="machine.ConfigValidationErrorEvent"></a>

### ConfigValidationErrorEvent
ConfigValidationErrorEvent is reported when config validation has failed.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| error | [string](#string) |  |  |






<a name="machine.ConnectRecord"></a>

### ConnectRecord



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| l4proto | [string](#string) |  |  |
| localip | [string](#string) |  |  |
| localport | [uint32](#uint32) |  |  |
| remoteip | [string](#string) |  |  |
| remoteport | [uint32](#uint32) |  |  |
| state | [ConnectRecord.State](#machine.ConnectRecord.State) |  |  |
| txqueue | [uint64](#uint64) |  |  |
| rxqueue | [uint64](#uint64) |  |  |
| tr | [ConnectRecord.TimerActive](#machine.ConnectRecord.TimerActive) |  |  |
| timerwhen | [uint64](#uint64) |  |  |
| retrnsmt | [uint64](#uint64) |  |  |
| uid | [uint32](#uint32) |  |  |
| timeout | [uint64](#uint64) |  |  |
| inode | [uint64](#uint64) |  |  |
| ref | [uint64](#uint64) |  |  |
| pointer | [uint64](#uint64) |  |  |
| process | [ConnectRecord.Process](#machine.ConnectRecord.Process) |  |  |
| netns | [string](#string) |  |  |






<a name="machine.ConnectRecord.Process"></a>

### ConnectRecord.Process



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pid | [uint32](#uint32) |  |  |
| name | [string](#string) |  |  |






<a name="machine.Container"></a>

### Container
The messages message containing the requested containers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| containers | [ContainerInfo](#machine.ContainerInfo) | repeated |  |






<a name="machine.ContainerInfo"></a>

### ContainerInfo
The messages message containing the requested containers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| id | [string](#string) |  |  |
| uid | [string](#string) |  |  |
| internal_id | [string](#string) |  |  |
| image | [string](#string) |  |  |
| pid | [uint32](#uint32) |  |  |
| status | [string](#string) |  |  |
| pod_id | [string](#string) |  |  |
| name | [string](#string) |  |  |
| network_namespace | [string](#string) |  |  |






<a name="machine.ContainersRequest"></a>

### ContainersRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| driver | [common.ContainerDriver](#common.ContainerDriver) |  | driver might be default "containerd" or "cri" |






<a name="machine.ContainersResponse"></a>

### ContainersResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Container](#machine.Container) | repeated |  |






<a name="machine.ControlPlaneConfig"></a>

### ControlPlaneConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [string](#string) |  |  |






<a name="machine.CopyRequest"></a>

### CopyRequest
CopyRequest describes a request to copy data out of Talos node

Copy produces .tar.gz archive which is streamed back to the caller


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| root_path | [string](#string) |  | Root path to start copying data out, it might be either a file or directory |






<a name="machine.DHCPOptionsConfig"></a>

### DHCPOptionsConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| route_metric | [uint32](#uint32) |  |  |






<a name="machine.DiskStat"></a>

### DiskStat



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| read_completed | [uint64](#uint64) |  |  |
| read_merged | [uint64](#uint64) |  |  |
| read_sectors | [uint64](#uint64) |  |  |
| read_time_ms | [uint64](#uint64) |  |  |
| write_completed | [uint64](#uint64) |  |  |
| write_merged | [uint64](#uint64) |  |  |
| write_sectors | [uint64](#uint64) |  |  |
| write_time_ms | [uint64](#uint64) |  |  |
| io_in_progress | [uint64](#uint64) |  |  |
| io_time_ms | [uint64](#uint64) |  |  |
| io_time_weighted_ms | [uint64](#uint64) |  |  |
| discard_completed | [uint64](#uint64) |  |  |
| discard_merged | [uint64](#uint64) |  |  |
| discard_sectors | [uint64](#uint64) |  |  |
| discard_time_ms | [uint64](#uint64) |  |  |






<a name="machine.DiskStats"></a>

### DiskStats



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| total | [DiskStat](#machine.DiskStat) |  |  |
| devices | [DiskStat](#machine.DiskStat) | repeated |  |






<a name="machine.DiskStatsResponse"></a>

### DiskStatsResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [DiskStats](#machine.DiskStats) | repeated |  |






<a name="machine.DiskUsageInfo"></a>

### DiskUsageInfo
DiskUsageInfo describes a file or directory's information for du command


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| name | [string](#string) |  | Name is the name (including prefixed path) of the file or directory |
| size | [int64](#int64) |  | Size indicates the number of bytes contained within the file |
| error | [string](#string) |  | Error describes any error encountered while trying to read the file information. |
| relative_name | [string](#string) |  | RelativeName is the name of the file or directory relative to the RootPath |






<a name="machine.DiskUsageRequest"></a>

### DiskUsageRequest
DiskUsageRequest describes a request to list disk usage of directories and regular files


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| recursion_depth | [int32](#int32) |  | RecursionDepth indicates how many levels of subdirectories should be recursed. The default (0) indicates that no limit should be enforced. |
| all | [bool](#bool) |  | All write sizes for all files, not just directories. |
| threshold | [int64](#int64) |  | Threshold exclude entries smaller than SIZE if positive, or entries greater than SIZE if negative. |
| paths | [string](#string) | repeated | DiskUsagePaths is the list of directories to calculate disk usage for. |






<a name="machine.DmesgRequest"></a>

### DmesgRequest
dmesg


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| follow | [bool](#bool) |  |  |
| tail | [bool](#bool) |  |  |






<a name="machine.EtcdAlarm"></a>

### EtcdAlarm



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| member_alarms | [EtcdMemberAlarm](#machine.EtcdMemberAlarm) | repeated |  |






<a name="machine.EtcdAlarmDisarm"></a>

### EtcdAlarmDisarm



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| member_alarms | [EtcdMemberAlarm](#machine.EtcdMemberAlarm) | repeated |  |






<a name="machine.EtcdAlarmDisarmResponse"></a>

### EtcdAlarmDisarmResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdAlarmDisarm](#machine.EtcdAlarmDisarm) | repeated |  |






<a name="machine.EtcdAlarmListResponse"></a>

### EtcdAlarmListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdAlarm](#machine.EtcdAlarm) | repeated |  |






<a name="machine.EtcdClusterDowngrade"></a>

### EtcdClusterDowngrade



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cluster_version | [string](#string) |  |  |






<a name="machine.EtcdDefragment"></a>

### EtcdDefragment



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.EtcdDefragmentResponse"></a>

### EtcdDefragmentResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdDefragment](#machine.EtcdDefragment) | repeated |  |






<a name="machine.EtcdDowngradeCancel"></a>

### EtcdDowngradeCancel



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| cluster_downgrade | [EtcdClusterDowngrade](#machine.EtcdClusterDowngrade) |  |  |






<a name="machine.EtcdDowngradeCancelResponse"></a>

### EtcdDowngradeCancelResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdDowngradeCancel](#machine.EtcdDowngradeCancel) | repeated |  |






<a name="machine.EtcdDowngradeEnable"></a>

### EtcdDowngradeEnable



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| cluster_downgrade | [EtcdClusterDowngrade](#machine.EtcdClusterDowngrade) |  |  |






<a name="machine.EtcdDowngradeEnableRequest"></a>

### EtcdDowngradeEnableRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| version | [string](#string) |  |  |






<a name="machine.EtcdDowngradeEnableResponse"></a>

### EtcdDowngradeEnableResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdDowngradeEnable](#machine.EtcdDowngradeEnable) | repeated |  |






<a name="machine.EtcdDowngradeValidate"></a>

### EtcdDowngradeValidate



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| cluster_downgrade | [EtcdClusterDowngrade](#machine.EtcdClusterDowngrade) |  |  |






<a name="machine.EtcdDowngradeValidateRequest"></a>

### EtcdDowngradeValidateRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| version | [string](#string) |  |  |






<a name="machine.EtcdDowngradeValidateResponse"></a>

### EtcdDowngradeValidateResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdDowngradeValidate](#machine.EtcdDowngradeValidate) | repeated |  |






<a name="machine.EtcdForfeitLeadership"></a>

### EtcdForfeitLeadership



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| member | [string](#string) |  |  |






<a name="machine.EtcdForfeitLeadershipRequest"></a>

### EtcdForfeitLeadershipRequest







<a name="machine.EtcdForfeitLeadershipResponse"></a>

### EtcdForfeitLeadershipResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdForfeitLeadership](#machine.EtcdForfeitLeadership) | repeated |  |






<a name="machine.EtcdLeaveCluster"></a>

### EtcdLeaveCluster



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.EtcdLeaveClusterRequest"></a>

### EtcdLeaveClusterRequest







<a name="machine.EtcdLeaveClusterResponse"></a>

### EtcdLeaveClusterResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdLeaveCluster](#machine.EtcdLeaveCluster) | repeated |  |






<a name="machine.EtcdMember"></a>

### EtcdMember
EtcdMember describes a single etcd member.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint64](#uint64) |  | member ID. |
| hostname | [string](#string) |  | human-readable name of the member. |
| peer_urls | [string](#string) | repeated | the list of URLs the member exposes to clients for communication. |
| client_urls | [string](#string) | repeated | the list of URLs the member exposes to the cluster for communication. |
| is_learner | [bool](#bool) |  | learner flag |






<a name="machine.EtcdMemberAlarm"></a>

### EtcdMemberAlarm



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| member_id | [uint64](#uint64) |  |  |
| alarm | [EtcdMemberAlarm.AlarmType](#machine.EtcdMemberAlarm.AlarmType) |  |  |






<a name="machine.EtcdMemberListRequest"></a>

### EtcdMemberListRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| query_local | [bool](#bool) |  |  |






<a name="machine.EtcdMemberListResponse"></a>

### EtcdMemberListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdMembers](#machine.EtcdMembers) | repeated |  |






<a name="machine.EtcdMemberStatus"></a>

### EtcdMemberStatus



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| storage_version | [string](#string) |  |  |
| member_id | [uint64](#uint64) |  |  |
| protocol_version | [string](#string) |  |  |
| db_size | [int64](#int64) |  |  |
| db_size_in_use | [int64](#int64) |  |  |
| leader | [uint64](#uint64) |  |  |
| raft_index | [uint64](#uint64) |  |  |
| raft_term | [uint64](#uint64) |  |  |
| raft_applied_index | [uint64](#uint64) |  |  |
| errors | [string](#string) | repeated |  |
| is_learner | [bool](#bool) |  |  |






<a name="machine.EtcdMembers"></a>

### EtcdMembers
EtcdMembers contains the list of members registered on the host.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| legacy_members | [string](#string) | repeated | list of member hostnames. |
| members | [EtcdMember](#machine.EtcdMember) | repeated | the list of etcd members registered on the node. |






<a name="machine.EtcdRecover"></a>

### EtcdRecover



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.EtcdRecoverResponse"></a>

### EtcdRecoverResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdRecover](#machine.EtcdRecover) | repeated |  |






<a name="machine.EtcdRemoveMember"></a>

### EtcdRemoveMember



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.EtcdRemoveMemberByID"></a>

### EtcdRemoveMemberByID



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.EtcdRemoveMemberByIDRequest"></a>

### EtcdRemoveMemberByIDRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| member_id | [uint64](#uint64) |  |  |






<a name="machine.EtcdRemoveMemberByIDResponse"></a>

### EtcdRemoveMemberByIDResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdRemoveMemberByID](#machine.EtcdRemoveMemberByID) | repeated |  |






<a name="machine.EtcdRemoveMemberRequest"></a>

### EtcdRemoveMemberRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| member | [string](#string) |  |  |






<a name="machine.EtcdRemoveMemberResponse"></a>

### EtcdRemoveMemberResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdRemoveMember](#machine.EtcdRemoveMember) | repeated |  |






<a name="machine.EtcdSnapshotRequest"></a>

### EtcdSnapshotRequest







<a name="machine.EtcdStatus"></a>

### EtcdStatus



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| member_status | [EtcdMemberStatus](#machine.EtcdMemberStatus) |  |  |






<a name="machine.EtcdStatusResponse"></a>

### EtcdStatusResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [EtcdStatus](#machine.EtcdStatus) | repeated |  |






<a name="machine.Event"></a>

### Event



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| data | [google.protobuf.Any](#google.protobuf.Any) |  |  |
| id | [string](#string) |  |  |
| actor_id | [string](#string) |  |  |






<a name="machine.EventsRequest"></a>

### EventsRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tail_events | [int32](#int32) |  |  |
| tail_id | [string](#string) |  |  |
| tail_seconds | [int32](#int32) |  |  |
| with_actor_id | [string](#string) |  |  |






<a name="machine.FeaturesInfo"></a>

### FeaturesInfo
FeaturesInfo describes individual Talos features that can be switched on or off.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rbac | [bool](#bool) |  | RBAC is true if role-based access control is enabled. |
| resource_redaction | [bool](#bool) |  | ResourceRedaction is true if the node supports redaction of the sensitive resource specs, i.e. if it understands the x-talos-dev-redact gRPC metadata header. |






<a name="machine.FileInfo"></a>

### FileInfo
FileInfo describes a file or directory's information


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| name | [string](#string) |  | Name is the name (including prefixed path) of the file or directory |
| size | [int64](#int64) |  | Size indicates the number of bytes contained within the file |
| mode | [uint32](#uint32) |  | Mode is the bitmap of UNIX mode/permission flags of the file |
| modified | [int64](#int64) |  | Modified indicates the UNIX timestamp at which the file was last modified |
| is_dir | [bool](#bool) |  | IsDir indicates that the file is a directory |
| error | [string](#string) |  | Error describes any error encountered while trying to read the file information. |
| link | [string](#string) |  | Link is filled with symlink target |
| relative_name | [string](#string) |  | RelativeName is the name of the file or directory relative to the RootPath |
| uid | [uint32](#uint32) |  | Owner uid |
| gid | [uint32](#uint32) |  | Owner gid |
| xattrs | [Xattr](#machine.Xattr) | repeated | Extended attributes (if present and requested) |






<a name="machine.GenerateClientConfiguration"></a>

### GenerateClientConfiguration



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| ca | [bytes](#bytes) |  | PEM-encoded CA certificate. |
| crt | [bytes](#bytes) |  | PEM-encoded generated client certificate. |
| key | [bytes](#bytes) |  | PEM-encoded generated client key. |
| talosconfig | [bytes](#bytes) |  | Client configuration (talosconfig) file content. |






<a name="machine.GenerateClientConfigurationRequest"></a>

### GenerateClientConfigurationRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| roles | [string](#string) | repeated | Roles in the generated client certificate. |
| crt_ttl | [google.protobuf.Duration](#google.protobuf.Duration) |  | Client certificate TTL. |






<a name="machine.GenerateClientConfigurationResponse"></a>

### GenerateClientConfigurationResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [GenerateClientConfiguration](#machine.GenerateClientConfiguration) | repeated |  |






<a name="machine.Hostname"></a>

### Hostname



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| hostname | [string](#string) |  |  |






<a name="machine.HostnameResponse"></a>

### HostnameResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Hostname](#machine.Hostname) | repeated |  |






<a name="machine.ImageListRequest"></a>

### ImageListRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [common.ContainerdNamespace](#common.ContainerdNamespace) |  | Containerd namespace to use. |






<a name="machine.ImageListResponse"></a>

### ImageListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| name | [string](#string) |  |  |
| digest | [string](#string) |  |  |
| size | [int64](#int64) |  |  |
| created_at | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |






<a name="machine.ImagePull"></a>

### ImagePull



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.ImagePullRequest"></a>

### ImagePullRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [common.ContainerdNamespace](#common.ContainerdNamespace) |  | Containerd namespace to use. |
| reference | [string](#string) |  | Image reference to pull. |






<a name="machine.ImagePullResponse"></a>

### ImagePullResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ImagePull](#machine.ImagePull) | repeated |  |






<a name="machine.InstallConfig"></a>

### InstallConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| install_disk | [string](#string) |  |  |
| install_image | [string](#string) |  |  |






<a name="machine.ListRequest"></a>

### ListRequest
ListRequest describes a request to list the contents of a directory.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| root | [string](#string) |  | Root indicates the root directory for the list. If not indicated, '/' is presumed. |
| recurse | [bool](#bool) |  | Recurse indicates that subdirectories should be recursed. |
| recursion_depth | [int32](#int32) |  | RecursionDepth indicates how many levels of subdirectories should be recursed. The default (0) indicates that no limit should be enforced. |
| types | [ListRequest.Type](#machine.ListRequest.Type) | repeated | Types indicates what file type should be returned. If not indicated, all files will be returned. |
| report_xattrs | [bool](#bool) |  | Report xattrs |






<a name="machine.LoadAvg"></a>

### LoadAvg



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| load1 | [double](#double) |  |  |
| load5 | [double](#double) |  |  |
| load15 | [double](#double) |  |  |






<a name="machine.LoadAvgResponse"></a>

### LoadAvgResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [LoadAvg](#machine.LoadAvg) | repeated |  |






<a name="machine.LogsContainer"></a>

### LogsContainer
LogsContainer describes all available registered log containers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| ids | [string](#string) | repeated |  |






<a name="machine.LogsContainersResponse"></a>

### LogsContainersResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [LogsContainer](#machine.LogsContainer) | repeated |  |






<a name="machine.LogsRequest"></a>

### LogsRequest
rpc logs
The request message containing the log source name.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| id | [string](#string) |  |  |
| driver | [common.ContainerDriver](#common.ContainerDriver) |  | driver might be default "containerd" or "cri" |
| follow | [bool](#bool) |  |  |
| tail_lines | [int32](#int32) |  |  |
| kind | [LogKind](#machine.LogKind) |  | VM serial history requires Admin. VM and service kinds require the system namespace. |






<a name="machine.MachineConfig"></a>

### MachineConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [MachineConfig.MachineType](#machine.MachineConfig.MachineType) |  |  |
| install_config | [InstallConfig](#machine.InstallConfig) |  |  |
| network_config | [NetworkConfig](#machine.NetworkConfig) |  |  |
| kubernetes_version | [string](#string) |  |  |






<a name="machine.MachineStatusEvent"></a>

### MachineStatusEvent
MachineStatusEvent reports changes to the MachineStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| stage | [MachineStatusEvent.MachineStage](#machine.MachineStatusEvent.MachineStage) |  |  |
| status | [MachineStatusEvent.MachineStatus](#machine.MachineStatusEvent.MachineStatus) |  |  |






<a name="machine.MachineStatusEvent.MachineStatus"></a>

### MachineStatusEvent.MachineStatus



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| unmet_conditions | [MachineStatusEvent.MachineStatus.UnmetCondition](#machine.MachineStatusEvent.MachineStatus.UnmetCondition) | repeated |  |






<a name="machine.MachineStatusEvent.MachineStatus.UnmetCondition"></a>

### MachineStatusEvent.MachineStatus.UnmetCondition



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| reason | [string](#string) |  |  |






<a name="machine.MemInfo"></a>

### MemInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| memtotal | [uint64](#uint64) |  |  |
| memfree | [uint64](#uint64) |  |  |
| memavailable | [uint64](#uint64) |  |  |
| buffers | [uint64](#uint64) |  |  |
| cached | [uint64](#uint64) |  |  |
| swapcached | [uint64](#uint64) |  |  |
| active | [uint64](#uint64) |  |  |
| inactive | [uint64](#uint64) |  |  |
| activeanon | [uint64](#uint64) |  |  |
| inactiveanon | [uint64](#uint64) |  |  |
| activefile | [uint64](#uint64) |  |  |
| inactivefile | [uint64](#uint64) |  |  |
| unevictable | [uint64](#uint64) |  |  |
| mlocked | [uint64](#uint64) |  |  |
| swaptotal | [uint64](#uint64) |  |  |
| swapfree | [uint64](#uint64) |  |  |
| dirty | [uint64](#uint64) |  |  |
| writeback | [uint64](#uint64) |  |  |
| anonpages | [uint64](#uint64) |  |  |
| mapped | [uint64](#uint64) |  |  |
| shmem | [uint64](#uint64) |  |  |
| slab | [uint64](#uint64) |  |  |
| sreclaimable | [uint64](#uint64) |  |  |
| sunreclaim | [uint64](#uint64) |  |  |
| kernelstack | [uint64](#uint64) |  |  |
| pagetables | [uint64](#uint64) |  |  |
| nfsunstable | [uint64](#uint64) |  |  |
| bounce | [uint64](#uint64) |  |  |
| writebacktmp | [uint64](#uint64) |  |  |
| commitlimit | [uint64](#uint64) |  |  |
| committedas | [uint64](#uint64) |  |  |
| vmalloctotal | [uint64](#uint64) |  |  |
| vmallocused | [uint64](#uint64) |  |  |
| vmallocchunk | [uint64](#uint64) |  |  |
| hardwarecorrupted | [uint64](#uint64) |  |  |
| anonhugepages | [uint64](#uint64) |  |  |
| shmemhugepages | [uint64](#uint64) |  |  |
| shmempmdmapped | [uint64](#uint64) |  |  |
| cmatotal | [uint64](#uint64) |  |  |
| cmafree | [uint64](#uint64) |  |  |
| hugepagestotal | [uint64](#uint64) |  |  |
| hugepagesfree | [uint64](#uint64) |  |  |
| hugepagesrsvd | [uint64](#uint64) |  |  |
| hugepagessurp | [uint64](#uint64) |  |  |
| hugepagesize | [uint64](#uint64) |  |  |
| directmap4k | [uint64](#uint64) |  |  |
| directmap2m | [uint64](#uint64) |  |  |
| directmap1g | [uint64](#uint64) |  |  |






<a name="machine.Memory"></a>

### Memory



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| meminfo | [MemInfo](#machine.MemInfo) |  |  |






<a name="machine.MemoryResponse"></a>

### MemoryResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Memory](#machine.Memory) | repeated |  |






<a name="machine.MetaDelete"></a>

### MetaDelete



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.MetaDeleteRequest"></a>

### MetaDeleteRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [uint32](#uint32) |  |  |






<a name="machine.MetaDeleteResponse"></a>

### MetaDeleteResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [MetaDelete](#machine.MetaDelete) | repeated |  |






<a name="machine.MetaWrite"></a>

### MetaWrite



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.MetaWriteRequest"></a>

### MetaWriteRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [uint32](#uint32) |  |  |
| value | [bytes](#bytes) |  |  |






<a name="machine.MetaWriteResponse"></a>

### MetaWriteResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [MetaWrite](#machine.MetaWrite) | repeated |  |






<a name="machine.MountStat"></a>

### MountStat
The messages message containing the requested processes.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| filesystem | [string](#string) |  |  |
| size | [uint64](#uint64) |  |  |
| available | [uint64](#uint64) |  |  |
| mounted_on | [string](#string) |  |  |






<a name="machine.Mounts"></a>

### Mounts
The messages message containing the requested df stats.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| stats | [MountStat](#machine.MountStat) | repeated |  |






<a name="machine.MountsResponse"></a>

### MountsResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Mounts](#machine.Mounts) | repeated |  |






<a name="machine.NetDev"></a>

### NetDev



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| rx_bytes | [uint64](#uint64) |  |  |
| rx_packets | [uint64](#uint64) |  |  |
| rx_errors | [uint64](#uint64) |  |  |
| rx_dropped | [uint64](#uint64) |  |  |
| rx_fifo | [uint64](#uint64) |  |  |
| rx_frame | [uint64](#uint64) |  |  |
| rx_compressed | [uint64](#uint64) |  |  |
| rx_multicast | [uint64](#uint64) |  |  |
| tx_bytes | [uint64](#uint64) |  |  |
| tx_packets | [uint64](#uint64) |  |  |
| tx_errors | [uint64](#uint64) |  |  |
| tx_dropped | [uint64](#uint64) |  |  |
| tx_fifo | [uint64](#uint64) |  |  |
| tx_collisions | [uint64](#uint64) |  |  |
| tx_carrier | [uint64](#uint64) |  |  |
| tx_compressed | [uint64](#uint64) |  |  |






<a name="machine.Netstat"></a>

### Netstat



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| connectrecord | [ConnectRecord](#machine.ConnectRecord) | repeated |  |






<a name="machine.NetstatRequest"></a>

### NetstatRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| filter | [NetstatRequest.Filter](#machine.NetstatRequest.Filter) |  |  |
| feature | [NetstatRequest.Feature](#machine.NetstatRequest.Feature) |  |  |
| l4proto | [NetstatRequest.L4proto](#machine.NetstatRequest.L4proto) |  |  |
| netns | [NetstatRequest.NetNS](#machine.NetstatRequest.NetNS) |  |  |






<a name="machine.NetstatRequest.Feature"></a>

### NetstatRequest.Feature



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pid | [bool](#bool) |  |  |






<a name="machine.NetstatRequest.L4proto"></a>

### NetstatRequest.L4proto



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tcp | [bool](#bool) |  |  |
| tcp6 | [bool](#bool) |  |  |
| udp | [bool](#bool) |  |  |
| udp6 | [bool](#bool) |  |  |
| udplite | [bool](#bool) |  |  |
| udplite6 | [bool](#bool) |  |  |
| raw | [bool](#bool) |  |  |
| raw6 | [bool](#bool) |  |  |






<a name="machine.NetstatRequest.NetNS"></a>

### NetstatRequest.NetNS



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hostnetwork | [bool](#bool) |  |  |
| netns | [string](#string) | repeated |  |
| allnetns | [bool](#bool) |  |  |






<a name="machine.NetstatResponse"></a>

### NetstatResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Netstat](#machine.Netstat) | repeated |  |






<a name="machine.NetworkConfig"></a>

### NetworkConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hostname | [string](#string) |  |  |
| interfaces | [NetworkDeviceConfig](#machine.NetworkDeviceConfig) | repeated |  |






<a name="machine.NetworkDeviceConfig"></a>

### NetworkDeviceConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| interface | [string](#string) |  |  |
| cidr | [string](#string) |  |  |
| mtu | [int32](#int32) |  |  |
| dhcp | [bool](#bool) |  |  |
| ignore | [bool](#bool) |  |  |
| dhcp_options | [DHCPOptionsConfig](#machine.DHCPOptionsConfig) |  |  |
| routes | [RouteConfig](#machine.RouteConfig) | repeated |  |






<a name="machine.NetworkDeviceStats"></a>

### NetworkDeviceStats



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| total | [NetDev](#machine.NetDev) |  |  |
| devices | [NetDev](#machine.NetDev) | repeated |  |






<a name="machine.NetworkDeviceStatsResponse"></a>

### NetworkDeviceStatsResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [NetworkDeviceStats](#machine.NetworkDeviceStats) | repeated |  |






<a name="machine.PacketCaptureRequest"></a>

### PacketCaptureRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| interface | [string](#string) |  | Interface name to perform packet capture on. |
| promiscuous | [bool](#bool) |  | Enable promiscuous mode. |
| snap_len | [uint32](#uint32) |  | Snap length in bytes. |
| bpf_filter | [BPFInstruction](#machine.BPFInstruction) | repeated | BPF filter. |






<a name="machine.PhaseEvent"></a>

### PhaseEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| phase | [string](#string) |  |  |
| action | [PhaseEvent.Action](#machine.PhaseEvent.Action) |  |  |






<a name="machine.PlatformInfo"></a>

### PlatformInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| mode | [string](#string) |  |  |






<a name="machine.Process"></a>

### Process



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| processes | [ProcessInfo](#machine.ProcessInfo) | repeated |  |






<a name="machine.ProcessInfo"></a>

### ProcessInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pid | [int32](#int32) |  |  |
| ppid | [int32](#int32) |  |  |
| state | [string](#string) |  |  |
| threads | [int32](#int32) |  |  |
| cpu_time | [double](#double) |  |  |
| virtual_memory | [uint64](#uint64) |  |  |
| resident_memory | [uint64](#uint64) |  |  |
| command | [string](#string) |  |  |
| executable | [string](#string) |  |  |
| args | [string](#string) |  |  |
| label | [string](#string) |  |  |






<a name="machine.ProcessesResponse"></a>

### ProcessesResponse
rpc processes


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Process](#machine.Process) | repeated |  |






<a name="machine.ReadRequest"></a>

### ReadRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| path | [string](#string) |  |  |






<a name="machine.Reboot"></a>

### Reboot
The reboot message containing the reboot status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| actor_id | [string](#string) |  |  |






<a name="machine.RebootRequest"></a>

### RebootRequest
rpc reboot


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [RebootRequest.Mode](#machine.RebootRequest.Mode) |  |  |






<a name="machine.RebootResponse"></a>

### RebootResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Reboot](#machine.Reboot) | repeated |  |






<a name="machine.Reset"></a>

### Reset
The reset message containing the restart status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| actor_id | [string](#string) |  |  |






<a name="machine.ResetPartitionSpec"></a>

### ResetPartitionSpec
rpc reset


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| label | [string](#string) |  |  |
| wipe | [bool](#bool) |  |  |






<a name="machine.ResetRequest"></a>

### ResetRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| graceful | [bool](#bool) |  | Graceful indicates whether node should leave etcd before the upgrade, it also enforces etcd checks before leaving. |
| reboot | [bool](#bool) |  | Reboot indicates whether node should reboot or halt after resetting. |
| system_partitions_to_wipe | [ResetPartitionSpec](#machine.ResetPartitionSpec) | repeated | System_partitions_to_wipe lists specific system disk partitions to be reset (wiped). If system_partitions_to_wipe is empty, all the partitions are erased. |
| user_disks_to_wipe | [string](#string) | repeated | UserDisksToWipe lists specific connected block devices to be reset (wiped). |
| mode | [ResetRequest.WipeMode](#machine.ResetRequest.WipeMode) |  | WipeMode defines which devices should be wiped. |






<a name="machine.ResetResponse"></a>

### ResetResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Reset](#machine.Reset) | repeated |  |






<a name="machine.Restart"></a>

### Restart



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.RestartEvent"></a>

### RestartEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cmd | [int64](#int64) |  |  |






<a name="machine.RestartRequest"></a>

### RestartRequest
rpc restart
The request message containing the process to restart.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| id | [string](#string) |  |  |
| driver | [common.ContainerDriver](#common.ContainerDriver) |  | driver might be default "containerd" or "cri" |






<a name="machine.RestartResponse"></a>

### RestartResponse
The messages message containing the restart status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Restart](#machine.Restart) | repeated |  |






<a name="machine.Rollback"></a>

### Rollback



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="machine.RollbackRequest"></a>

### RollbackRequest
rpc rollback






<a name="machine.RollbackResponse"></a>

### RollbackResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Rollback](#machine.Rollback) | repeated |  |






<a name="machine.RouteConfig"></a>

### RouteConfig



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| network | [string](#string) |  |  |
| gateway | [string](#string) |  |  |
| metric | [uint32](#uint32) |  |  |






<a name="machine.SequenceEvent"></a>

### SequenceEvent
rpc events


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sequence | [string](#string) |  |  |
| action | [SequenceEvent.Action](#machine.SequenceEvent.Action) |  |  |
| error | [common.Error](#common.Error) |  |  |






<a name="machine.ServiceEvent"></a>

### ServiceEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| msg | [string](#string) |  |  |
| state | [string](#string) |  |  |
| ts | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |






<a name="machine.ServiceEvents"></a>

### ServiceEvents



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| events | [ServiceEvent](#machine.ServiceEvent) | repeated |  |






<a name="machine.ServiceHealth"></a>

### ServiceHealth



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| unknown | [bool](#bool) |  |  |
| healthy | [bool](#bool) |  |  |
| last_message | [string](#string) |  |  |
| last_change | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |






<a name="machine.ServiceInfo"></a>

### ServiceInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |
| state | [string](#string) |  |  |
| events | [ServiceEvents](#machine.ServiceEvents) |  |  |
| health | [ServiceHealth](#machine.ServiceHealth) |  |  |






<a name="machine.ServiceList"></a>

### ServiceList
rpc servicelist


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| services | [ServiceInfo](#machine.ServiceInfo) | repeated |  |






<a name="machine.ServiceListResponse"></a>

### ServiceListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ServiceList](#machine.ServiceList) | repeated |  |






<a name="machine.ServiceRestart"></a>

### ServiceRestart



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| resp | [string](#string) |  |  |






<a name="machine.ServiceRestartRequest"></a>

### ServiceRestartRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |






<a name="machine.ServiceRestartResponse"></a>

### ServiceRestartResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ServiceRestart](#machine.ServiceRestart) | repeated |  |






<a name="machine.ServiceStart"></a>

### ServiceStart



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| resp | [string](#string) |  |  |






<a name="machine.ServiceStartRequest"></a>

### ServiceStartRequest
rpc servicestart


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |






<a name="machine.ServiceStartResponse"></a>

### ServiceStartResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ServiceStart](#machine.ServiceStart) | repeated |  |






<a name="machine.ServiceStateEvent"></a>

### ServiceStateEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| service | [string](#string) |  |  |
| action | [ServiceStateEvent.Action](#machine.ServiceStateEvent.Action) |  |  |
| message | [string](#string) |  |  |
| health | [ServiceHealth](#machine.ServiceHealth) |  |  |






<a name="machine.ServiceStop"></a>

### ServiceStop



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| resp | [string](#string) |  |  |






<a name="machine.ServiceStopRequest"></a>

### ServiceStopRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |






<a name="machine.ServiceStopResponse"></a>

### ServiceStopResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [ServiceStop](#machine.ServiceStop) | repeated |  |






<a name="machine.Shutdown"></a>

### Shutdown
rpc shutdown
The messages message containing the shutdown status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| actor_id | [string](#string) |  |  |






<a name="machine.ShutdownRequest"></a>

### ShutdownRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| force | [bool](#bool) |  | Force indicates whether node should shutdown without first cordening and draining |






<a name="machine.ShutdownResponse"></a>

### ShutdownResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Shutdown](#machine.Shutdown) | repeated |  |






<a name="machine.SoftIRQStat"></a>

### SoftIRQStat



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hi | [uint64](#uint64) |  |  |
| timer | [uint64](#uint64) |  |  |
| net_tx | [uint64](#uint64) |  |  |
| net_rx | [uint64](#uint64) |  |  |
| block | [uint64](#uint64) |  |  |
| block_io_poll | [uint64](#uint64) |  |  |
| tasklet | [uint64](#uint64) |  |  |
| sched | [uint64](#uint64) |  |  |
| hrtimer | [uint64](#uint64) |  |  |
| rcu | [uint64](#uint64) |  |  |






<a name="machine.Stat"></a>

### Stat
The messages message containing the requested stat.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| id | [string](#string) |  |  |
| memory_usage | [uint64](#uint64) |  |  |
| cpu_usage | [uint64](#uint64) |  |  |
| pod_id | [string](#string) |  |  |
| name | [string](#string) |  |  |






<a name="machine.Stats"></a>

### Stats
The messages message containing the requested stats.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| stats | [Stat](#machine.Stat) | repeated |  |






<a name="machine.StatsRequest"></a>

### StatsRequest
The request message containing the containerd namespace.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| namespace | [string](#string) |  |  |
| driver | [common.ContainerDriver](#common.ContainerDriver) |  | driver might be default "containerd" or "cri" |






<a name="machine.StatsResponse"></a>

### StatsResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Stats](#machine.Stats) | repeated |  |






<a name="machine.SystemStat"></a>

### SystemStat



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| boot_time | [uint64](#uint64) |  |  |
| cpu_total | [CPUStat](#machine.CPUStat) |  |  |
| cpu | [CPUStat](#machine.CPUStat) | repeated |  |
| irq_total | [uint64](#uint64) |  |  |
| irq | [uint64](#uint64) | repeated |  |
| context_switches | [uint64](#uint64) |  |  |
| process_created | [uint64](#uint64) |  |  |
| process_running | [uint64](#uint64) |  |  |
| process_blocked | [uint64](#uint64) |  |  |
| soft_irq_total | [uint64](#uint64) |  |  |
| soft_irq | [SoftIRQStat](#machine.SoftIRQStat) |  |  |






<a name="machine.SystemStatResponse"></a>

### SystemStatResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [SystemStat](#machine.SystemStat) | repeated |  |






<a name="machine.TaskEvent"></a>

### TaskEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [string](#string) |  |  |
| action | [TaskEvent.Action](#machine.TaskEvent.Action) |  |  |






<a name="machine.Upgrade"></a>

### Upgrade



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| ack | [string](#string) |  |  |
| actor_id | [string](#string) |  |  |






<a name="machine.UpgradeRequest"></a>

### UpgradeRequest
rpc upgrade


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| preserve | [bool](#bool) |  |  |
| stage | [bool](#bool) |  |  |
| force | [bool](#bool) |  |  |
| reboot_mode | [UpgradeRequest.RebootMode](#machine.UpgradeRequest.RebootMode) |  |  |






<a name="machine.UpgradeResponse"></a>

### UpgradeResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Upgrade](#machine.Upgrade) | repeated |  |






<a name="machine.Version"></a>

### Version



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| version | [VersionInfo](#machine.VersionInfo) |  |  |
| platform | [PlatformInfo](#machine.PlatformInfo) |  |  |
| features | [FeaturesInfo](#machine.FeaturesInfo) |  | Features describe individual Talos features that can be switched on or off. |






<a name="machine.VersionInfo"></a>

### VersionInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tag | [string](#string) |  |  |
| sha | [string](#string) |  |  |
| built | [string](#string) |  |  |
| go_version | [string](#string) |  |  |
| os | [string](#string) |  |  |
| arch | [string](#string) |  |  |






<a name="machine.VersionResponse"></a>

### VersionResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Version](#machine.Version) | repeated |  |






<a name="machine.Xattr"></a>

### Xattr



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| data | [bytes](#bytes) |  |  |





 <!-- end messages -->


<a name="machine.ApplyConfigurationRequest.Mode"></a>

### ApplyConfigurationRequest.Mode


| Name | Number | Description |
| ---- | ------ | ----------- |
| REBOOT | 0 | Deprecated: use AUTO or NO_REBOOT instead |
| AUTO | 1 |  |
| NO_REBOOT | 2 |  |
| STAGED | 3 |  |
| TRY | 4 |  |



<a name="machine.ConnectRecord.State"></a>

### ConnectRecord.State


| Name | Number | Description |
| ---- | ------ | ----------- |
| RESERVED | 0 |  |
| ESTABLISHED | 1 |  |
| SYN_SENT | 2 |  |
| SYN_RECV | 3 |  |
| FIN_WAIT1 | 4 |  |
| FIN_WAIT2 | 5 |  |
| TIME_WAIT | 6 |  |
| CLOSE | 7 |  |
| CLOSEWAIT | 8 |  |
| LASTACK | 9 |  |
| LISTEN | 10 |  |
| CLOSING | 11 |  |



<a name="machine.ConnectRecord.TimerActive"></a>

### ConnectRecord.TimerActive


| Name | Number | Description |
| ---- | ------ | ----------- |
| OFF | 0 |  |
| ON | 1 |  |
| KEEPALIVE | 2 |  |
| TIMEWAIT | 3 |  |
| PROBE | 4 |  |



<a name="machine.EtcdMemberAlarm.AlarmType"></a>

### EtcdMemberAlarm.AlarmType


| Name | Number | Description |
| ---- | ------ | ----------- |
| NONE | 0 |  |
| NOSPACE | 1 |  |
| CORRUPT | 2 |  |



<a name="machine.ListRequest.Type"></a>

### ListRequest.Type
File type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| REGULAR | 0 | Regular file (not directory, symlink, etc). |
| DIRECTORY | 1 | Directory. |
| SYMLINK | 2 | Symbolic link. |



<a name="machine.LogKind"></a>

### LogKind
LogKind selects the log source independently of the container namespace.

| Name | Number | Description |
| ---- | ------ | ----------- |
| LOG_KIND_UNSPECIFIED | 0 | Preserve legacy service/container routing when the selector is omitted. |
| LOG_KIND_CONTAINER | 1 |  |
| LOG_KIND_VM | 2 |  |
| LOG_KIND_SERVICE | 3 |  |



<a name="machine.MachineConfig.MachineType"></a>

### MachineConfig.MachineType


| Name | Number | Description |
| ---- | ------ | ----------- |
| TYPE_UNKNOWN | 0 |  |
| TYPE_INIT | 1 |  |
| TYPE_CONTROL_PLANE | 2 |  |
| TYPE_WORKER | 3 |  |



<a name="machine.MachineStatusEvent.MachineStage"></a>

### MachineStatusEvent.MachineStage


| Name | Number | Description |
| ---- | ------ | ----------- |
| UNKNOWN | 0 |  |
| BOOTING | 1 |  |
| INSTALLING | 2 |  |
| MAINTENANCE | 3 |  |
| RUNNING | 4 |  |
| REBOOTING | 5 |  |
| SHUTTING_DOWN | 6 |  |
| RESETTING | 7 |  |
| UPGRADING | 8 |  |



<a name="machine.NetstatRequest.Filter"></a>

### NetstatRequest.Filter


| Name | Number | Description |
| ---- | ------ | ----------- |
| ALL | 0 |  |
| CONNECTED | 1 |  |
| LISTENING | 2 |  |



<a name="machine.PhaseEvent.Action"></a>

### PhaseEvent.Action


| Name | Number | Description |
| ---- | ------ | ----------- |
| START | 0 |  |
| STOP | 1 |  |



<a name="machine.RebootRequest.Mode"></a>

### RebootRequest.Mode


| Name | Number | Description |
| ---- | ------ | ----------- |
| DEFAULT | 0 |  |
| POWERCYCLE | 1 |  |
| FORCE | 2 |  |



<a name="machine.ResetRequest.WipeMode"></a>

### ResetRequest.WipeMode


| Name | Number | Description |
| ---- | ------ | ----------- |
| ALL | 0 |  |
| SYSTEM_DISK | 1 |  |
| USER_DISKS | 2 |  |



<a name="machine.SequenceEvent.Action"></a>

### SequenceEvent.Action


| Name | Number | Description |
| ---- | ------ | ----------- |
| NOOP | 0 |  |
| START | 1 |  |
| STOP | 2 |  |



<a name="machine.ServiceStateEvent.Action"></a>

### ServiceStateEvent.Action


| Name | Number | Description |
| ---- | ------ | ----------- |
| INITIALIZED | 0 |  |
| PREPARING | 1 |  |
| WAITING | 2 |  |
| RUNNING | 3 |  |
| STOPPING | 4 |  |
| FINISHED | 5 |  |
| FAILED | 6 |  |
| SKIPPED | 7 |  |
| STARTING | 8 |  |



<a name="machine.TaskEvent.Action"></a>

### TaskEvent.Action


| Name | Number | Description |
| ---- | ------ | ----------- |
| START | 0 |  |
| STOP | 1 |  |



<a name="machine.UpgradeRequest.RebootMode"></a>

### UpgradeRequest.RebootMode


| Name | Number | Description |
| ---- | ------ | ----------- |
| DEFAULT | 0 |  |
| POWERCYCLE | 1 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.MachineService"></a>

### MachineService
The machine service definition.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| ApplyConfiguration | [ApplyConfigurationRequest](#machine.ApplyConfigurationRequest) | [ApplyConfigurationResponse](#machine.ApplyConfigurationResponse) |  |
| Bootstrap | [BootstrapRequest](#machine.BootstrapRequest) | [BootstrapResponse](#machine.BootstrapResponse) | Bootstrap method makes control plane node enter etcd bootstrap mode. Node aborts etcd join sequence and creates single-node etcd cluster. If recover_etcd argument is specified, etcd is recovered from a snapshot uploaded with EtcdRecover. |
| Containers | [ContainersRequest](#machine.ContainersRequest) | [ContainersResponse](#machine.ContainersResponse) |  |
| Copy | [CopyRequest](#machine.CopyRequest) | [.common.Data](#common.Data) stream |  |
| CPUFreqStats | [.google.protobuf.Empty](#google.protobuf.Empty) | [CPUFreqStatsResponse](#machine.CPUFreqStatsResponse) |  |
| CPUInfo | [.google.protobuf.Empty](#google.protobuf.Empty) | [CPUInfoResponse](#machine.CPUInfoResponse) |  |
| DiskStats | [.google.protobuf.Empty](#google.protobuf.Empty) | [DiskStatsResponse](#machine.DiskStatsResponse) |  |
| Dmesg | [DmesgRequest](#machine.DmesgRequest) | [.common.Data](#common.Data) stream |  |
| Events | [EventsRequest](#machine.EventsRequest) | [Event](#machine.Event) stream |  |
| EtcdMemberList | [EtcdMemberListRequest](#machine.EtcdMemberListRequest) | [EtcdMemberListResponse](#machine.EtcdMemberListResponse) |  |
| EtcdRemoveMemberByID | [EtcdRemoveMemberByIDRequest](#machine.EtcdRemoveMemberByIDRequest) | [EtcdRemoveMemberByIDResponse](#machine.EtcdRemoveMemberByIDResponse) | EtcdRemoveMemberByID removes a member from the etcd cluster identified by member ID. This API should be used to remove members which don't have an associated Talos node anymore. To remove a member with a running Talos node, use EtcdLeaveCluster API on the node to be removed. |
| EtcdLeaveCluster | [EtcdLeaveClusterRequest](#machine.EtcdLeaveClusterRequest) | [EtcdLeaveClusterResponse](#machine.EtcdLeaveClusterResponse) |  |
| EtcdForfeitLeadership | [EtcdForfeitLeadershipRequest](#machine.EtcdForfeitLeadershipRequest) | [EtcdForfeitLeadershipResponse](#machine.EtcdForfeitLeadershipResponse) |  |
| EtcdRecover | [.common.Data](#common.Data) stream | [EtcdRecoverResponse](#machine.EtcdRecoverResponse) | EtcdRecover method uploads etcd data snapshot created with EtcdSnapshot to the node. Snapshot can be later used to recover the cluster via Bootstrap method. |
| EtcdSnapshot | [EtcdSnapshotRequest](#machine.EtcdSnapshotRequest) | [.common.Data](#common.Data) stream | EtcdSnapshot method creates etcd data snapshot (backup) from the local etcd instance and streams it back to the client. This method is available only on control plane nodes (which run etcd). |
| EtcdAlarmList | [.google.protobuf.Empty](#google.protobuf.Empty) | [EtcdAlarmListResponse](#machine.EtcdAlarmListResponse) | EtcdAlarmList lists etcd alarms for the current node. This method is available only on control plane nodes (which run etcd). |
| EtcdAlarmDisarm | [.google.protobuf.Empty](#google.protobuf.Empty) | [EtcdAlarmDisarmResponse](#machine.EtcdAlarmDisarmResponse) | EtcdAlarmDisarm disarms etcd alarms for the current node. This method is available only on control plane nodes (which run etcd). |
| EtcdDefragment | [.google.protobuf.Empty](#google.protobuf.Empty) | [EtcdDefragmentResponse](#machine.EtcdDefragmentResponse) | EtcdDefragment defragments etcd data directory for the current node. Defragmentation is a resource-heavy operation, so it should only run on a specific node. This method is available only on control plane nodes (which run etcd). |
| EtcdStatus | [.google.protobuf.Empty](#google.protobuf.Empty) | [EtcdStatusResponse](#machine.EtcdStatusResponse) | EtcdStatus returns etcd status for the current member. This method is available only on control plane nodes (which run etcd). |
| EtcdDowngradeValidate | [EtcdDowngradeValidateRequest](#machine.EtcdDowngradeValidateRequest) | [EtcdDowngradeValidateResponse](#machine.EtcdDowngradeValidateResponse) | EtcdDowngradeValidate validates etcd cluster for downgrade to a specific version. This method is available only on control plane nodes (which run etcd). |
| EtcdDowngradeEnable | [EtcdDowngradeEnableRequest](#machine.EtcdDowngradeEnableRequest) | [EtcdDowngradeEnableResponse](#machine.EtcdDowngradeEnableResponse) | EtcdDowngradeEnable enables etcd cluster downgrade to a specific version. This method is available only on control plane nodes (which run etcd). |
| EtcdDowngradeCancel | [.google.protobuf.Empty](#google.protobuf.Empty) | [EtcdDowngradeCancelResponse](#machine.EtcdDowngradeCancelResponse) | EtcdDowngradeCancel cancels etcd cluster downgrade that is in progress. This method is available only on control plane nodes (which run etcd). |
| Hostname | [.google.protobuf.Empty](#google.protobuf.Empty) | [HostnameResponse](#machine.HostnameResponse) |  |
| Kubeconfig | [.google.protobuf.Empty](#google.protobuf.Empty) | [.common.Data](#common.Data) stream |  |
| List | [ListRequest](#machine.ListRequest) | [FileInfo](#machine.FileInfo) stream |  |
| DiskUsage | [DiskUsageRequest](#machine.DiskUsageRequest) | [DiskUsageInfo](#machine.DiskUsageInfo) stream |  |
| LoadAvg | [.google.protobuf.Empty](#google.protobuf.Empty) | [LoadAvgResponse](#machine.LoadAvgResponse) |  |
| Logs | [LogsRequest](#machine.LogsRequest) | [.common.Data](#common.Data) stream |  |
| LogsContainers | [.google.protobuf.Empty](#google.protobuf.Empty) | [LogsContainersResponse](#machine.LogsContainersResponse) |  |
| Memory | [.google.protobuf.Empty](#google.protobuf.Empty) | [MemoryResponse](#machine.MemoryResponse) |  |
| Mounts | [.google.protobuf.Empty](#google.protobuf.Empty) | [MountsResponse](#machine.MountsResponse) |  |
| NetworkDeviceStats | [.google.protobuf.Empty](#google.protobuf.Empty) | [NetworkDeviceStatsResponse](#machine.NetworkDeviceStatsResponse) |  |
| Processes | [.google.protobuf.Empty](#google.protobuf.Empty) | [ProcessesResponse](#machine.ProcessesResponse) |  |
| Read | [ReadRequest](#machine.ReadRequest) | [.common.Data](#common.Data) stream |  |
| Reboot | [RebootRequest](#machine.RebootRequest) | [RebootResponse](#machine.RebootResponse) |  |
| Restart | [RestartRequest](#machine.RestartRequest) | [RestartResponse](#machine.RestartResponse) |  |
| Rollback | [RollbackRequest](#machine.RollbackRequest) | [RollbackResponse](#machine.RollbackResponse) |  |
| Reset | [ResetRequest](#machine.ResetRequest) | [ResetResponse](#machine.ResetResponse) |  |
| ServiceList | [.google.protobuf.Empty](#google.protobuf.Empty) | [ServiceListResponse](#machine.ServiceListResponse) |  |
| ServiceRestart | [ServiceRestartRequest](#machine.ServiceRestartRequest) | [ServiceRestartResponse](#machine.ServiceRestartResponse) |  |
| ServiceStart | [ServiceStartRequest](#machine.ServiceStartRequest) | [ServiceStartResponse](#machine.ServiceStartResponse) |  |
| ServiceStop | [ServiceStopRequest](#machine.ServiceStopRequest) | [ServiceStopResponse](#machine.ServiceStopResponse) |  |
| Shutdown | [ShutdownRequest](#machine.ShutdownRequest) | [ShutdownResponse](#machine.ShutdownResponse) |  |
| Stats | [StatsRequest](#machine.StatsRequest) | [StatsResponse](#machine.StatsResponse) |  |
| SystemStat | [.google.protobuf.Empty](#google.protobuf.Empty) | [SystemStatResponse](#machine.SystemStatResponse) |  |
| Upgrade | [UpgradeRequest](#machine.UpgradeRequest) | [UpgradeResponse](#machine.UpgradeResponse) | Upgrade initiates the upgrade of the node to a new version of Talos.<br><br>Use LifecycleService Upgrade RPC instead. |
| Version | [.google.protobuf.Empty](#google.protobuf.Empty) | [VersionResponse](#machine.VersionResponse) |  |
| GenerateClientConfiguration | [GenerateClientConfigurationRequest](#machine.GenerateClientConfigurationRequest) | [GenerateClientConfigurationResponse](#machine.GenerateClientConfigurationResponse) | GenerateClientConfiguration generates talosctl client configuration (talosconfig). |
| PacketCapture | [PacketCaptureRequest](#machine.PacketCaptureRequest) | [.common.Data](#common.Data) stream | PacketCapture performs packet capture and streams back pcap file. |
| Netstat | [NetstatRequest](#machine.NetstatRequest) | [NetstatResponse](#machine.NetstatResponse) | Netstat provides information about network connections. |
| MetaWrite | [MetaWriteRequest](#machine.MetaWriteRequest) | [MetaWriteResponse](#machine.MetaWriteResponse) | MetaWrite writes a META key-value pair. |
| MetaDelete | [MetaDeleteRequest](#machine.MetaDeleteRequest) | [MetaDeleteResponse](#machine.MetaDeleteResponse) | MetaDelete deletes a META key. |
| ImageList | [ImageListRequest](#machine.ImageListRequest) | [ImageListResponse](#machine.ImageListResponse) stream | ImageList lists images in the CRI.<br><br>Use ImageService List RPC instead. |
| ImagePull | [ImagePullRequest](#machine.ImagePullRequest) | [ImagePullResponse](#machine.ImagePullResponse) | ImagePull pulls an image into the CRI.<br><br>Use ImageService Pull RPC instead. |

 <!-- end services -->



<a name="machine/md.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/md.proto



<a name="machine.MDDestroyRequest"></a>

### MDDestroyRequest
MDDestroyRequest identifies the array device to tear down.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  | Device is the full array device path to destroy (e.g. "/dev/disk/by-id/md-name-data"). |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.MDService"></a>

### MDService
MDService maintains MD (Multiple Device, software RAID) arrays.

  - Destroy: stop the array and clear member superblocks.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Destroy | [MDDestroyRequest](#machine.MDDestroyRequest) | [.google.protobuf.Empty](#google.protobuf.Empty) | Destroy stops the array and clears the superblock on every member.<br><br>The array must not be in use (e.g. mounted or claimed by another device) at the time of the call. |

 <!-- end services -->



<a name="machine/storage.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/storage.proto



<a name="machine.StorageServiceStatfsRequest"></a>

### StorageServiceStatfsRequest
StorageServiceStatfsRequest is the request message for Statfs.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| path | [string](#string) |  | Path is the mount point or a file/directory within the mounted file system. |






<a name="machine.StorageServiceStatfsResponse"></a>

### StorageServiceStatfsResponse
StorageServiceStatfsResponse is the response message for Statfs.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint64](#uint64) |  | Size is the total size of the volume in bytes. |
| used | [uint64](#uint64) |  | Used is the amount of used space in bytes. |
| available | [uint64](#uint64) |  | Available is the amount of space available to unprivileged users in bytes. |
| inodes | [uint64](#uint64) |  | Inodes is the total number of inodes in the filesystem. |
| inodes_used | [uint64](#uint64) |  | InodesUsed is the number of used inodes. |
| inodes_free | [uint64](#uint64) |  | InodesFree is the number of free inodes. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.StorageService"></a>

### StorageService
The storage service provides utilities for working with disks and block devices.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Statfs | [StorageServiceStatfsRequest](#machine.StorageServiceStatfsRequest) | [StorageServiceStatfsResponse](#machine.StorageServiceStatfsResponse) | Statfs returns filesystem statistics for the filesystem containing the given path. |

 <!-- end services -->



<a name="machine/storagepool.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## machine/storagepool.proto



<a name="machine.StoragePoolServiceDeleteRequest"></a>

### StoragePoolServiceDeleteRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool_id | [string](#string) |  |  |
| name | [string](#string) |  |  |






<a name="machine.StoragePoolServiceDeleteResponse"></a>

### StoragePoolServiceDeleteResponse







<a name="machine.StoragePoolServiceListRequest"></a>

### StoragePoolServiceListRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool_id | [string](#string) |  |  |






<a name="machine.StoragePoolServiceListResponse"></a>

### StoragePoolServiceListResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| size | [uint64](#uint64) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="machine.StoragePoolService"></a>

### StoragePoolService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| List | [StoragePoolServiceListRequest](#machine.StoragePoolServiceListRequest) | [StoragePoolServiceListResponse](#machine.StoragePoolServiceListResponse) stream |  |
| Delete | [StoragePoolServiceDeleteRequest](#machine.StoragePoolServiceDeleteRequest) | [StoragePoolServiceDeleteResponse](#machine.StoragePoolServiceDeleteResponse) |  |

 <!-- end services -->



<a name="resource/config/config.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/config/config.proto



<a name="resource.config.MachineConfigSpec"></a>

### MachineConfigSpec
MessageConfigSpec is the spec for the config.MachineConfig resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| yaml_marshalled | [bytes](#bytes) |  | Contains YAML marshalled machine configuration.<br><br>Byte representation is preserved as the machine configuration was submitted to the node. |






<a name="resource.config.MachineTypeSpec"></a>

### MachineTypeSpec
MachineTypeSpec is the spec for the config.MachineType resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| machine_type | [MachineType](#resource.config.MachineType) |  |  |





 <!-- end messages -->


<a name="resource.config.MachineType"></a>

### MachineType
MachineType matches machine.Type constants.

| Name | Number | Description |
| ---- | ------ | ----------- |
| UNKNOWN | 0 |  |
| INIT | 1 |  |
| CONTROL_PLANE | 2 |  |
| WORKER | 3 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/enums/enums.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/enums/enums.proto


 <!-- end messages -->


<a name="talos.resource.definitions.enums.BlockEncryptionKeyType"></a>

### BlockEncryptionKeyType
BlockEncryptionKeyType describes encryption key type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ENCRYPTION_KEY_STATIC | 0 |  |
| ENCRYPTION_KEY_NODE_ID | 1 |  |
| ENCRYPTION_KEY_KMS | 2 |  |
| ENCRYPTION_KEY_TPM | 3 |  |



<a name="talos.resource.definitions.enums.BlockEncryptionProviderType"></a>

### BlockEncryptionProviderType
BlockEncryptionProviderType describes encryption provider type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ENCRYPTION_PROVIDER_NONE | 0 |  |
| ENCRYPTION_PROVIDER_LUKS2 | 1 |  |



<a name="talos.resource.definitions.enums.BlockFSParameterType"></a>

### BlockFSParameterType
BlockFSParameterType describes Filesystem Parameter type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| FS_PARAMETER_TYPE_STRING_VALUE | 0 |  |
| FS_PARAMETER_TYPE_BOOLEAN_VALUE | 1 |  |
| FS_PARAMETER_TYPE_BINARY_VALUE | 2 |  |



<a name="talos.resource.definitions.enums.BlockFilesystemType"></a>

### BlockFilesystemType
BlockFilesystemType describes filesystem type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| FILESYSTEM_TYPE_NONE | 0 |  |
| FILESYSTEM_TYPE_XFS | 1 |  |
| FILESYSTEM_TYPE_VFAT | 2 |  |
| FILESYSTEM_TYPE_EXT4 | 3 |  |
| FILESYSTEM_TYPE_ISO9660 | 4 |  |
| FILESYSTEM_TYPE_SWAP | 5 |  |
| FILESYSTEM_TYPE_VIRTIOFS | 6 |  |
| FILESYSTEM_TYPE_BTRFS | 7 |  |
| FILESYSTEM_TYPE_NFS | 8 |  |
| FILESYSTEM_TYPE_TMPFS | 9 |  |



<a name="talos.resource.definitions.enums.BlockNFSLocking"></a>

### BlockNFSLocking
BlockNFSLocking controls NFSv3 lock coordination.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NFS_LOCKING_LOCAL | 0 |  |
| NFS_LOCKING_REMOTE | 1 |  |



<a name="talos.resource.definitions.enums.BlockNFSRecovery"></a>

### BlockNFSRecovery
BlockNFSRecovery controls client behavior after an NFS request times out.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NFS_RECOVERY_HARD | 0 |  |
| NFS_RECOVERY_SOFT | 1 |  |
| NFS_RECOVERY_SOFT_ERROR | 2 |  |



<a name="talos.resource.definitions.enums.BlockNFSSecurity"></a>

### BlockNFSSecurity
BlockNFSSecurity identifies an NFS RPC security flavor.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NFS_SECURITY_NONE | 0 |  |
| NFS_SECURITY_SYS | 1 |  |



<a name="talos.resource.definitions.enums.BlockNFSTransport"></a>

### BlockNFSTransport
BlockNFSTransport identifies an NFS transport protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NFS_TRANSPORT_TCP | 0 |  |
| NFS_TRANSPORT_TCP6 | 1 |  |
| NFS_TRANSPORT_UDP | 2 |  |
| NFS_TRANSPORT_UDP6 | 3 |  |



<a name="talos.resource.definitions.enums.BlockNFSVersion"></a>

### BlockNFSVersion
BlockNFSVersion describes an NFS protocol version.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NFS_VERSION3 | 0 |  |
| NFS_VERSION4 | 1 |  |
| NFS_VERSION4_POINT1 | 2 |  |
| NFS_VERSION4_POINT2 | 3 |  |



<a name="talos.resource.definitions.enums.BlockVolumePhase"></a>

### BlockVolumePhase
BlockVolumePhase describes volume phase.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VOLUME_PHASE_WAITING | 0 |  |
| VOLUME_PHASE_FAILED | 1 |  |
| VOLUME_PHASE_MISSING | 2 |  |
| VOLUME_PHASE_LOCATED | 3 |  |
| VOLUME_PHASE_PROVISIONED | 4 |  |
| VOLUME_PHASE_PREPARED | 5 |  |
| VOLUME_PHASE_READY | 6 |  |
| VOLUME_PHASE_CLOSED | 7 |  |



<a name="talos.resource.definitions.enums.BlockVolumeType"></a>

### BlockVolumeType
BlockVolumeType describes volume type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VOLUME_TYPE_PARTITION | 0 |  |
| VOLUME_TYPE_DISK | 1 |  |
| VOLUME_TYPE_TMPFS | 2 |  |
| VOLUME_TYPE_DIRECTORY | 3 |  |
| VOLUME_TYPE_SYMLINK | 4 |  |
| VOLUME_TYPE_OVERLAY | 5 |  |
| VOLUME_TYPE_EXTERNAL | 6 |  |



<a name="talos.resource.definitions.enums.ContainersContainerDependencyCondition"></a>

### ContainersContainerDependencyCondition
ContainersContainerDependencyCondition describes what a container waits for in a container it depends on.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_DEPENDENCY_CONDITION_RUNNING | 0 |  |
| CONTAINER_DEPENDENCY_CONDITION_SUCCEEDED | 1 |  |



<a name="talos.resource.definitions.enums.ContainersContainerHealth"></a>

### ContainersContainerHealth
ContainersContainerHealth is the coarse user-facing status.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_HEALTH_PENDING | 0 |  |
| CONTAINER_HEALTH_PULLING | 1 |  |
| CONTAINER_HEALTH_HEALTHY | 2 |  |
| CONTAINER_HEALTH_DEGRADED | 3 |  |



<a name="talos.resource.definitions.enums.ContainersContainerImagePhase"></a>

### ContainersContainerImagePhase
ContainersContainerImagePhase describes the state of a container's image pull.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_IMAGE_PHASE_PENDING | 0 |  |
| CONTAINER_IMAGE_PHASE_PULLING | 1 |  |
| CONTAINER_IMAGE_PHASE_READY | 2 |  |
| CONTAINER_IMAGE_PHASE_FAILED | 3 |  |



<a name="talos.resource.definitions.enums.ContainersContainerInstancePhase"></a>

### ContainersContainerInstancePhase
ContainersContainerInstancePhase describes the state of a container instance's execution.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_INSTANCE_PHASE_CREATED | 0 |  |
| CONTAINER_INSTANCE_PHASE_RUNNING | 1 |  |
| CONTAINER_INSTANCE_PHASE_TERMINATED | 2 |  |
| CONTAINER_INSTANCE_PHASE_FAILED | 3 |  |



<a name="talos.resource.definitions.enums.ContainersContainerRestartPolicy"></a>

### ContainersContainerRestartPolicy
ContainersContainerRestartPolicy describes when a container is restarted after it exits.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_RESTART_POLICY_ALWAYS | 0 |  |
| CONTAINER_RESTART_POLICY_ON_FAILURE | 1 |  |
| CONTAINER_RESTART_POLICY_NEVER | 2 |  |



<a name="talos.resource.definitions.enums.ContainersContainerState"></a>

### ContainersContainerState
ContainersContainerState describes where a container is in its lifecycle (internal representation).

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTAINER_STATE_PENDING | 0 |  |
| CONTAINER_STATE_PULLING | 1 |  |
| CONTAINER_STATE_STARTING | 2 |  |
| CONTAINER_STATE_RUNNING | 3 |  |
| CONTAINER_STATE_EXITED | 4 |  |
| CONTAINER_STATE_BACKOFF | 5 |  |
| CONTAINER_STATE_STOPPING | 6 |  |
| CONTAINER_STATE_SUCCEEDED | 7 |  |
| CONTAINER_STATE_FAILED | 8 |  |



<a name="talos.resource.definitions.enums.CriImageCacheCopyStatus"></a>

### CriImageCacheCopyStatus
CriImageCacheCopyStatus describes image cache copy status type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| IMAGE_CACHE_COPY_STATUS_UNKNOWN | 0 |  |
| IMAGE_CACHE_COPY_STATUS_SKIPPED | 1 |  |
| IMAGE_CACHE_COPY_STATUS_PENDING | 2 |  |
| IMAGE_CACHE_COPY_STATUS_READY | 3 |  |



<a name="talos.resource.definitions.enums.CriImageCacheStatus"></a>

### CriImageCacheStatus
CriImageCacheStatus describes image cache status type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| IMAGE_CACHE_STATUS_UNKNOWN | 0 |  |
| IMAGE_CACHE_STATUS_DISABLED | 1 |  |
| IMAGE_CACHE_STATUS_PREPARING | 2 |  |
| IMAGE_CACHE_STATUS_READY | 3 |  |



<a name="talos.resource.definitions.enums.EtcdMembershipPhase"></a>

### EtcdMembershipPhase
EtcdMembershipPhase describes the phase of the etcd cluster membership of this machine.

| Name | Number | Description |
| ---- | ------ | ----------- |
| MEMBERSHIP_PHASE_PREPARING | 0 | MembershipPhasePreparing means that the prerequisites (etcd spec, PKI, etcd data volume) are not ready yet. |
| MEMBERSHIP_PHASE_JOINING | 1 | MembershipPhaseJoining means that the etcd data is empty, and the machine is either trying to join an existing etcd cluster, or it is waiting for the bootstrap request. |
| MEMBERSHIP_PHASE_LEARNER | 2 | MembershipPhaseLearner means that the machine joined the etcd cluster as a learner, and it is not promoted to a voting member yet.<br><br>The etcd data of a learner is disposable: if etcd is interrupted in this phase, the data is wiped, and the machine joins the cluster from scratch. |
| MEMBERSHIP_PHASE_MEMBER | 3 | MembershipPhaseMember means that the machine is a (voting) member of the etcd cluster. |
| MEMBERSHIP_PHASE_LEAVING | 4 | MembershipPhaseLeaving means that the machine is in the process of leaving the etcd cluster. |
| MEMBERSHIP_PHASE_LEFT | 5 | MembershipPhaseLeft means that the machine left the etcd cluster, and the etcd data was wiped. |



<a name="talos.resource.definitions.enums.HardwarePCIDriverRebindPhase"></a>

### HardwarePCIDriverRebindPhase
HardwarePCIDriverRebindPhase describes the phase of a PCI driver rebind.

| Name | Number | Description |
| ---- | ------ | ----------- |
| PCI_DRIVER_REBIND_PHASE_PENDING | 0 |  |
| PCI_DRIVER_REBIND_PHASE_MOVING | 1 |  |
| PCI_DRIVER_REBIND_PHASE_BOUND | 2 |  |
| PCI_DRIVER_REBIND_PHASE_RELEASING | 3 |  |
| PCI_DRIVER_REBIND_PHASE_FAILED | 4 |  |



<a name="talos.resource.definitions.enums.HypervisorCloudInitPhase"></a>

### HypervisorCloudInitPhase
HypervisorCloudInitPhase describes observed seed availability, not COSI metadata lifecycle.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CLOUD_INIT_PHASE_UNKNOWN | 0 |  |
| CLOUD_INIT_PHASE_NOT_READY | 1 |  |
| CLOUD_INIT_PHASE_READY | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorContentLibraryPhase"></a>

### HypervisorContentLibraryPhase
HypervisorContentLibraryPhase describes observed library availability, not COSI metadata lifecycle.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONTENT_LIBRARY_PHASE_UNKNOWN | 0 |  |
| CONTENT_LIBRARY_PHASE_NOT_READY | 1 |  |
| CONTENT_LIBRARY_PHASE_READY | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorVirtualMachineDiskPhase"></a>

### HypervisorVirtualMachineDiskPhase
HypervisorVirtualMachineDiskPhase describes observed disk attachability, not COSI metadata lifecycle.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_DISK_PHASE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_DISK_PHASE_NOT_READY | 1 |  |
| VIRTUAL_MACHINE_DISK_PHASE_READY | 2 |  |
| VIRTUAL_MACHINE_DISK_PHASE_OBSERVATION_UNAVAILABLE | 3 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersPowerState"></a>

### HypervisorhelpersPowerState
HypervisorhelpersPowerState is the power state a virtual machine is driven towards.

| Name | Number | Description |
| ---- | ------ | ----------- |
| POWER_STATE_UNKNOWN | 0 |  |
| POWER_STATE_RUNNING | 1 |  |
| POWER_STATE_STOPPED | 2 |  |
| POWER_STATE_SUSPENDED | 3 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskBus"></a>

### HypervisorhelpersVirtualMachineDiskBus
HypervisorhelpersVirtualMachineDiskBus is the controller a disk is attached to.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_DISK_BUS_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_DISK_BUS_VIRTIO | 1 |  |
| VIRTUAL_MACHINE_DISK_BUS_SCSI | 2 |  |
| VIRTUAL_MACHINE_DISK_BUS_SATA | 3 |  |
| VIRTUAL_MACHINE_DISK_BUS_NV_ME | 4 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskFormat"></a>

### HypervisorhelpersVirtualMachineDiskFormat
HypervisorhelpersVirtualMachineDiskFormat is the on-disk format of a virtual machine disk.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_DISK_FORMAT_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_DISK_FORMAT_RAW | 1 |  |
| VIRTUAL_MACHINE_DISK_FORMAT_QCOW2 | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineDiskType"></a>

### HypervisorhelpersVirtualMachineDiskType
HypervisorhelpersVirtualMachineDiskType is the kind of device a disk is presented as.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_DISK_TYPE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_DISK_TYPE_DISK | 1 |  |
| VIRTUAL_MACHINE_DISK_TYPE_CDROM | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineFirmwareType"></a>

### HypervisorhelpersVirtualMachineFirmwareType
HypervisorhelpersVirtualMachineFirmwareType is the firmware a virtual machine boots.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_FIRMWARE_TYPE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_FIRMWARE_TYPE_UEFI | 1 |  |
| VIRTUAL_MACHINE_FIRMWARE_TYPE_BIOS | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineInterfaceAttachment"></a>

### HypervisorhelpersVirtualMachineInterfaceAttachment
HypervisorhelpersVirtualMachineInterfaceAttachment is how a guest interface is attached to its host link.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_INTERFACE_ATTACHMENT_MACVTAP | 0 |  |
| VIRTUAL_MACHINE_INTERFACE_ATTACHMENT_BRIDGE | 1 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineNUMAMode"></a>

### HypervisorhelpersVirtualMachineNUMAMode
HypervisorhelpersVirtualMachineNUMAMode is how guest memory is bound to the host NUMA nodes it is placed on.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_NUMA_MODE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_NUMA_MODE_STRICT | 1 |  |
| VIRTUAL_MACHINE_NUMA_MODE_PREFERRED | 2 |  |
| VIRTUAL_MACHINE_NUMA_MODE_INTERLEAVE | 3 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState"></a>

### HypervisorhelpersVirtualMachinePowerState
HypervisorhelpersVirtualMachinePowerState is the observed power state of a virtual machine.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_POWER_STATE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_POWER_STATE_RUNNING | 1 |  |
| VIRTUAL_MACHINE_POWER_STATE_STOPPED | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy"></a>

### HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy
HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy selects a libvirt CPU feature policy.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_REQUIRE | 1 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_DISABLE | 2 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_OPTIONAL | 3 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_FORCE | 4 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_FEATURE_POLICY_FORBID | 5 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUMode"></a>

### HypervisorhelpersVirtualMachineProfileCPUMode
HypervisorhelpersVirtualMachineProfileCPUMode selects the guest CPU exposure mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_PROFILE_CPU_MODE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_MODE_HOST_MODEL | 1 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_MODE_HOST_PASSTHROUGH | 2 |  |
| VIRTUAL_MACHINE_PROFILE_CPU_MODE_CUSTOM | 3 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfilePITTickPolicy"></a>

### HypervisorhelpersVirtualMachineProfilePITTickPolicy
HypervisorhelpersVirtualMachineProfilePITTickPolicy selects how the emulated PIT delivers ticks the guest missed.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_PROFILE_PIT_TICK_POLICY_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_PROFILE_PIT_TICK_POLICY_DELAY | 1 |  |
| VIRTUAL_MACHINE_PROFILE_PIT_TICK_POLICY_DISCARD | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileRTCTickPolicy"></a>

### HypervisorhelpersVirtualMachineProfileRTCTickPolicy
HypervisorhelpersVirtualMachineProfileRTCTickPolicy selects how the emulated RTC delivers ticks the guest missed.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_PROFILE_RTC_TICK_POLICY_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_PROFILE_RTC_TICK_POLICY_CATCHUP | 1 |  |
| VIRTUAL_MACHINE_PROFILE_RTC_TICK_POLICY_DELAY | 2 |  |



<a name="talos.resource.definitions.enums.HypervisorhelpersVirtualMachineStage"></a>

### HypervisorhelpersVirtualMachineStage
HypervisorhelpersVirtualMachineStage describes how far the observed VM has converged to its desired state.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VIRTUAL_MACHINE_STAGE_UNKNOWN | 0 |  |
| VIRTUAL_MACHINE_STAGE_PENDING | 1 |  |
| VIRTUAL_MACHINE_STAGE_READY | 2 |  |
| VIRTUAL_MACHINE_STAGE_ERROR | 3 |  |



<a name="talos.resource.definitions.enums.KubespanPeerState"></a>

### KubespanPeerState
KubespanPeerState is KubeSpan peer current state.

| Name | Number | Description |
| ---- | ------ | ----------- |
| PEER_STATE_UNKNOWN | 0 |  |
| PEER_STATE_UP | 1 |  |
| PEER_STATE_DOWN | 2 |  |



<a name="talos.resource.definitions.enums.MachineType"></a>

### MachineType
MachineType represents a machine type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| TYPE_UNKNOWN | 0 | TypeUnknown represents undefined node type, when there is no machine configuration yet. |
| TYPE_INIT | 1 | TypeInit type designates the first control plane node to come up. You can think of it like a bootstrap node. This node will perform the initial steps to bootstrap the cluster -- generation of TLS assets, starting of the control plane, etc. |
| TYPE_CONTROL_PLANE | 2 | TypeControlPlane designates the node as a control plane member. This means it will host etcd along with the Kubernetes controlplane components such as API Server, Controller Manager, Scheduler. |
| TYPE_WORKER | 3 | TypeWorker designates the node as a worker node. This means it will be an available compute node for scheduling workloads. |



<a name="talos.resource.definitions.enums.NethelpersADLACPActive"></a>

### NethelpersADLACPActive
NethelpersADLACPActive is ADLACPActive.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ADLACP_ACTIVE_OFF | 0 |  |
| ADLACP_ACTIVE_ON | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersADSelect"></a>

### NethelpersADSelect
NethelpersADSelect is ADSelect.

| Name | Number | Description |
| ---- | ------ | ----------- |
| AD_SELECT_STABLE | 0 |  |
| AD_SELECT_BANDWIDTH | 1 |  |
| AD_SELECT_COUNT | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersARPAllTargets"></a>

### NethelpersARPAllTargets
NethelpersARPAllTargets is an ARP targets mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ARP_ALL_TARGETS_ANY | 0 |  |
| ARP_ALL_TARGETS_ALL | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersARPValidate"></a>

### NethelpersARPValidate
NethelpersARPValidate is an ARP Validation mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ARP_VALIDATE_NONE | 0 |  |
| ARP_VALIDATE_ACTIVE | 1 |  |
| ARP_VALIDATE_BACKUP | 2 |  |
| ARP_VALIDATE_ALL | 3 |  |
| ARP_VALIDATE_FILTER | 4 |  |
| ARP_VALIDATE_FILTER_ACTIVE | 5 |  |
| ARP_VALIDATE_FILTER_BACKUP | 6 |  |



<a name="talos.resource.definitions.enums.NethelpersAddressFlag"></a>

### NethelpersAddressFlag
NethelpersAddressFlag wraps IFF_* constants.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_ADDRESSFLAG_UNSPECIFIED | 0 |  |
| ADDRESS_TEMPORARY | 1 |  |
| ADDRESS_NO_DAD | 2 |  |
| ADDRESS_OPTIMISTIC | 4 |  |
| ADDRESS_DAD_FAILED | 8 |  |
| ADDRESS_HOME | 16 |  |
| ADDRESS_DEPRECATED | 32 |  |
| ADDRESS_TENTATIVE | 64 |  |
| ADDRESS_PERMANENT | 128 |  |
| ADDRESS_MANAGEMENT_TEMP | 256 |  |
| ADDRESS_NO_PREFIX_ROUTE | 512 |  |
| ADDRESS_MC_AUTO_JOIN | 1024 |  |
| ADDRESS_STABLE_PRIVACY | 2048 |  |



<a name="talos.resource.definitions.enums.NethelpersAddressSortAlgorithm"></a>

### NethelpersAddressSortAlgorithm
NethelpersAddressSortAlgorithm is an internal address sorting algorithm.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ADDRESS_SORT_ALGORITHM_V1 | 0 |  |
| ADDRESS_SORT_ALGORITHM_V2 | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersAutoHostnameKind"></a>

### NethelpersAutoHostnameKind
NethelpersAutoHostnameKind is a kind of automatically generated hostname.

| Name | Number | Description |
| ---- | ------ | ----------- |
| AUTO_HOSTNAME_KIND_OFF | 0 |  |
| AUTO_HOSTNAME_KIND_ADDR | 1 |  |
| AUTO_HOSTNAME_KIND_STABLE | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersBGPSessionState"></a>

### NethelpersBGPSessionState
NethelpersBGPSessionState is the state of a BGP peering session (RFC 4271 FSM).

| Name | Number | Description |
| ---- | ------ | ----------- |
| BGP_SESSION_STATE_UNKNOWN | 0 |  |
| BGP_SESSION_STATE_IDLE | 1 |  |
| BGP_SESSION_STATE_CONNECT | 2 |  |
| BGP_SESSION_STATE_ACTIVE | 3 |  |
| BGP_SESSION_STATE_OPEN_SENT | 4 |  |
| BGP_SESSION_STATE_OPEN_CONFIRM | 5 |  |
| BGP_SESSION_STATE_ESTABLISHED | 6 |  |



<a name="talos.resource.definitions.enums.NethelpersBondMode"></a>

### NethelpersBondMode
NethelpersBondMode is a bond mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| BOND_MODE_ROUNDROBIN | 0 |  |
| BOND_MODE_ACTIVE_BACKUP | 1 |  |
| BOND_MODE_XOR | 2 |  |
| BOND_MODE_BROADCAST | 3 |  |
| BOND_MODE8023_AD | 4 |  |
| BOND_MODE_TLB | 5 |  |
| BOND_MODE_ALB | 6 |  |



<a name="talos.resource.definitions.enums.NethelpersBondXmitHashPolicy"></a>

### NethelpersBondXmitHashPolicy
NethelpersBondXmitHashPolicy is a bond hash policy.

| Name | Number | Description |
| ---- | ------ | ----------- |
| BOND_XMIT_POLICY_LAYER2 | 0 |  |
| BOND_XMIT_POLICY_LAYER34 | 1 |  |
| BOND_XMIT_POLICY_LAYER23 | 2 |  |
| BOND_XMIT_POLICY_ENCAP23 | 3 |  |
| BOND_XMIT_POLICY_ENCAP34 | 4 |  |



<a name="talos.resource.definitions.enums.NethelpersClientIdentifier"></a>

### NethelpersClientIdentifier
NethelpersClientIdentifier is a DHCP client identifier.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CLIENT_IDENTIFIER_NONE | 0 |  |
| CLIENT_IDENTIFIER_MAC | 1 |  |
| CLIENT_IDENTIFIER_DUID | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersConntrackState"></a>

### NethelpersConntrackState
NethelpersConntrackState is a conntrack state.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_CONNTRACKSTATE_UNSPECIFIED | 0 |  |
| CONNTRACK_STATE_NEW | 8 |  |
| CONNTRACK_STATE_RELATED | 4 |  |
| CONNTRACK_STATE_ESTABLISHED | 2 |  |
| CONNTRACK_STATE_INVALID | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersDNSProtocol"></a>

### NethelpersDNSProtocol
NethelpersDNSProtocol is a kind of DNS protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| DNS_PROTOCOL_DEFAULT | 0 |  |
| DNS_PROTOCOL_DNS_OVER_TLS | 1 |  |
| DNS_PROTOCOL_DNS_OVER_HTTP | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersDuplex"></a>

### NethelpersDuplex
NethelpersDuplex wraps ethtool.Duplex for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| HALF | 0 |  |
| FULL | 1 |  |
| UNKNOWN | 255 |  |



<a name="talos.resource.definitions.enums.NethelpersFailOverMAC"></a>

### NethelpersFailOverMAC
NethelpersFailOverMAC is a MAC failover mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| FAIL_OVER_MAC_NONE | 0 |  |
| FAIL_OVER_MAC_ACTIVE | 1 |  |
| FAIL_OVER_MAC_FOLLOW | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersFamily"></a>

### NethelpersFamily
NethelpersFamily is a network family.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_FAMILY_UNSPECIFIED | 0 |  |
| FAMILY_INET4 | 2 |  |
| FAMILY_INET6 | 10 |  |



<a name="talos.resource.definitions.enums.NethelpersICMPType"></a>

### NethelpersICMPType
NethelpersICMPType is a ICMP or ICMPv6 packet type.

ICMP and ICMPv6 type numbers overlap, so the constant should be used with the matching protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_ICMPTYPE_UNSPECIFIED | 0 |  |
| ICMP_TYPE_TIMESTAMP_REQUEST | 13 |  |
| ICMP_TYPE_TIMESTAMP_REPLY | 14 |  |
| ICMP_TYPE_ADDRESS_MASK_REQUEST | 17 |  |
| ICMP_TYPE_ADDRESS_MASK_REPLY | 18 |  |
| ICM_PV6_TYPE_ROUTER_SOLICITATION | 133 | ICMPv6 Neighbor Discovery message types (RFC 4861). |
| ICM_PV6_TYPE_ROUTER_ADVERTISEMENT | 134 |  |
| ICM_PV6_TYPE_NEIGHBOR_SOLICITATION | 135 |  |
| ICM_PV6_TYPE_NEIGHBOR_ADVERTISEMENT | 136 |  |
| ICM_PV6_TYPE_REDIRECT | 137 |  |



<a name="talos.resource.definitions.enums.NethelpersLACPRate"></a>

### NethelpersLACPRate
NethelpersLACPRate is a LACP rate.

| Name | Number | Description |
| ---- | ------ | ----------- |
| LACP_RATE_SLOW | 0 |  |
| LACP_RATE_FAST | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersLinkType"></a>

### NethelpersLinkType
NethelpersLinkType is a link type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| LINK_NETROM | 0 |  |
| LINK_ETHER | 1 |  |
| LINK_EETHER | 2 |  |
| LINK_AX25 | 3 |  |
| LINK_PRONET | 4 |  |
| LINK_CHAOS | 5 |  |
| LINK_IEE802 | 6 |  |
| LINK_ARCNET | 7 |  |
| LINK_ATALK | 8 |  |
| LINK_DLCI | 15 |  |
| LINK_ATM | 19 |  |
| LINK_METRICOM | 23 |  |
| LINK_IEEE1394 | 24 |  |
| LINK_EUI64 | 27 |  |
| LINK_INFINIBAND | 32 |  |
| LINK_SLIP | 256 |  |
| LINK_CSLIP | 257 |  |
| LINK_SLIP6 | 258 |  |
| LINK_CSLIP6 | 259 |  |
| LINK_RSRVD | 260 |  |
| LINK_ADAPT | 264 |  |
| LINK_ROSE | 270 |  |
| LINK_X25 | 271 |  |
| LINK_HWX25 | 272 |  |
| LINK_CAN | 280 |  |
| LINK_PPP | 512 |  |
| LINK_CISCO | 513 |  |
| LINK_HDLC | 513 |  |
| LINK_LAPB | 516 |  |
| LINK_DDCMP | 517 |  |
| LINK_RAWHDLC | 518 |  |
| LINK_TUNNEL | 768 |  |
| LINK_TUNNEL6 | 769 |  |
| LINK_FRAD | 770 |  |
| LINK_SKIP | 771 |  |
| LINK_LOOPBCK | 772 |  |
| LINK_LOCALTLK | 773 |  |
| LINK_FDDI | 774 |  |
| LINK_BIF | 775 |  |
| LINK_SIT | 776 |  |
| LINK_IPDDP | 777 |  |
| LINK_IPGRE | 778 |  |
| LINK_PIMREG | 779 |  |
| LINK_HIPPI | 780 |  |
| LINK_ASH | 781 |  |
| LINK_ECONET | 782 |  |
| LINK_IRDA | 783 |  |
| LINK_FCPP | 784 |  |
| LINK_FCAL | 785 |  |
| LINK_FCPL | 786 |  |
| LINK_FCFABRIC | 787 |  |
| LINK_FCFABRIC1 | 788 |  |
| LINK_FCFABRIC2 | 789 |  |
| LINK_FCFABRIC3 | 790 |  |
| LINK_FCFABRIC4 | 791 |  |
| LINK_FCFABRIC5 | 792 |  |
| LINK_FCFABRIC6 | 793 |  |
| LINK_FCFABRIC7 | 794 |  |
| LINK_FCFABRIC8 | 795 |  |
| LINK_FCFABRIC9 | 796 |  |
| LINK_FCFABRIC10 | 797 |  |
| LINK_FCFABRIC11 | 798 |  |
| LINK_FCFABRIC12 | 799 |  |
| LINK_IEE802TR | 800 |  |
| LINK_IEE80211 | 801 |  |
| LINK_IEE80211PRISM | 802 |  |
| LINK_IEE80211_RADIOTAP | 803 |  |
| LINK_IEE8021154 | 804 |  |
| LINK_IEE8021154MONITOR | 805 |  |
| LINK_PHONET | 820 |  |
| LINK_PHONETPIPE | 821 |  |
| LINK_CAIF | 822 |  |
| LINK_IP6GRE | 823 |  |
| LINK_NETLINK | 824 |  |
| LINK6_LOWPAN | 825 |  |
| LINK_VOID | 65535 |  |
| LINK_NONE | 65534 |  |



<a name="talos.resource.definitions.enums.NethelpersMacvlanMode"></a>

### NethelpersMacvlanMode
NethelpersMacvlanMode is a MACVLAN operating mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_MACVLANMODE_UNSPECIFIED | 0 |  |
| MACVLAN_MODE_PRIVATE | 1 |  |
| MACVLAN_MODE_VEPA | 2 |  |
| MACVLAN_MODE_BRIDGE | 4 |  |
| MACVLAN_MODE_PASSTHRU | 8 |  |
| MACVLAN_MODE_SOURCE | 16 |  |



<a name="talos.resource.definitions.enums.NethelpersMatchOperator"></a>

### NethelpersMatchOperator
NethelpersMatchOperator is a netfilter match operator.

| Name | Number | Description |
| ---- | ------ | ----------- |
| OPERATOR_EQUAL | 0 |  |
| OPERATOR_NOT_EQUAL | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersNfTablesChainHook"></a>

### NethelpersNfTablesChainHook
NethelpersNfTablesChainHook wraps nftables.ChainHook for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CHAIN_HOOK_PREROUTING | 0 |  |
| CHAIN_HOOK_INPUT | 1 |  |
| CHAIN_HOOK_FORWARD | 2 |  |
| CHAIN_HOOK_OUTPUT | 3 |  |
| CHAIN_HOOK_POSTROUTING | 4 |  |



<a name="talos.resource.definitions.enums.NethelpersNfTablesChainPriority"></a>

### NethelpersNfTablesChainPriority
NethelpersNfTablesChainPriority wraps nftables.ChainPriority for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_NFTABLESCHAINPRIORITY_UNSPECIFIED | 0 |  |
| CHAIN_PRIORITY_FIRST | -2147483648 |  |
| CHAIN_PRIORITY_CONNTRACK_DEFRAG | -400 |  |
| CHAIN_PRIORITY_RAW | -300 |  |
| CHAIN_PRIORITY_SE_LINUX_FIRST | -225 |  |
| CHAIN_PRIORITY_CONNTRACK | -200 |  |
| CHAIN_PRIORITY_MANGLE | -150 |  |
| CHAIN_PRIORITY_NAT_DEST | -100 |  |
| CHAIN_PRIORITY_FILTER | 0 |  |
| CHAIN_PRIORITY_SECURITY | 50 |  |
| CHAIN_PRIORITY_NAT_SOURCE | 100 |  |
| CHAIN_PRIORITY_SE_LINUX_LAST | 225 |  |
| CHAIN_PRIORITY_CONNTRACK_HELPER | 300 |  |
| CHAIN_PRIORITY_LAST | 2147483647 |  |



<a name="talos.resource.definitions.enums.NethelpersNfTablesVerdict"></a>

### NethelpersNfTablesVerdict
NethelpersNfTablesVerdict wraps nftables.Verdict for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| VERDICT_DROP | 0 |  |
| VERDICT_ACCEPT | 1 |  |



<a name="talos.resource.definitions.enums.NethelpersOperationalState"></a>

### NethelpersOperationalState
NethelpersOperationalState wraps rtnetlink.OperationalState for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| OPER_STATE_UNKNOWN | 0 |  |
| OPER_STATE_NOT_PRESENT | 1 |  |
| OPER_STATE_DOWN | 2 |  |
| OPER_STATE_LOWER_LAYER_DOWN | 3 |  |
| OPER_STATE_TESTING | 4 |  |
| OPER_STATE_DORMANT | 5 |  |
| OPER_STATE_UP | 6 |  |



<a name="talos.resource.definitions.enums.NethelpersPort"></a>

### NethelpersPort
NethelpersPort wraps ethtool.Port for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| TWISTED_PAIR | 0 |  |
| AUI | 1 |  |
| MII | 2 |  |
| FIBRE | 3 |  |
| BNC | 4 |  |
| DIRECT_ATTACH | 5 |  |
| NONE | 239 |  |
| OTHER | 255 |  |



<a name="talos.resource.definitions.enums.NethelpersPrimaryReselect"></a>

### NethelpersPrimaryReselect
NethelpersPrimaryReselect is an ARP targets mode.

| Name | Number | Description |
| ---- | ------ | ----------- |
| PRIMARY_RESELECT_ALWAYS | 0 |  |
| PRIMARY_RESELECT_BETTER | 1 |  |
| PRIMARY_RESELECT_FAILURE | 2 |  |



<a name="talos.resource.definitions.enums.NethelpersProtocol"></a>

### NethelpersProtocol
NethelpersProtocol is a inet protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_PROTOCOL_UNSPECIFIED | 0 |  |
| PROTOCOL_ICMP | 1 |  |
| PROTOCOL_TCP | 6 |  |
| PROTOCOL_UDP | 17 |  |
| PROTOCOL_ICM_PV6 | 58 |  |



<a name="talos.resource.definitions.enums.NethelpersRouteFlag"></a>

### NethelpersRouteFlag
NethelpersRouteFlag wraps RTM_F_* constants.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_ROUTEFLAG_UNSPECIFIED | 0 |  |
| ROUTE_NOTIFY | 256 |  |
| ROUTE_CLONED | 512 |  |
| ROUTE_EQUALIZE | 1024 |  |
| ROUTE_PREFIX | 2048 |  |
| ROUTE_LOOKUP_TABLE | 4096 |  |
| ROUTE_FIB_MATCH | 8192 |  |
| ROUTE_OFFLOAD | 16384 |  |
| ROUTE_TRAP | 32768 |  |



<a name="talos.resource.definitions.enums.NethelpersRouteProtocol"></a>

### NethelpersRouteProtocol
NethelpersRouteProtocol is a routing protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| PROTOCOL_UNSPEC | 0 |  |
| PROTOCOL_REDIRECT | 1 |  |
| PROTOCOL_KERNEL | 2 |  |
| PROTOCOL_BOOT | 3 |  |
| PROTOCOL_STATIC | 4 |  |
| PROTOCOL_RA | 9 |  |
| PROTOCOL_MRT | 10 |  |
| PROTOCOL_ZEBRA | 11 |  |
| PROTOCOL_BIRD | 12 |  |
| PROTOCOL_DNROUTED | 13 |  |
| PROTOCOL_XORP | 14 |  |
| PROTOCOL_NTK | 15 |  |
| PROTOCOL_DHCP | 16 |  |
| PROTOCOL_MRTD | 17 |  |
| PROTOCOL_KEEPALIVED | 18 |  |
| PROTOCOL_BABEL | 42 |  |
| PROTOCOL_OPENR | 99 |  |
| PROTOCOL_BGP | 186 |  |
| PROTOCOL_ISIS | 187 |  |
| PROTOCOL_OSPF | 188 |  |
| PROTOCOL_RIP | 189 |  |
| PROTOCOL_EIGRP | 192 |  |



<a name="talos.resource.definitions.enums.NethelpersRouteType"></a>

### NethelpersRouteType
NethelpersRouteType is a route type.

| Name | Number | Description |
| ---- | ------ | ----------- |
| TYPE_UNSPEC | 0 |  |
| TYPE_UNICAST | 1 |  |
| TYPE_LOCAL | 2 |  |
| TYPE_BROADCAST | 3 |  |
| TYPE_ANYCAST | 4 |  |
| TYPE_MULTICAST | 5 |  |
| TYPE_BLACKHOLE | 6 |  |
| TYPE_UNREACHABLE | 7 |  |
| TYPE_PROHIBIT | 8 |  |
| TYPE_THROW | 9 |  |
| TYPE_NAT | 10 |  |
| TYPE_X_RESOLVE | 11 |  |



<a name="talos.resource.definitions.enums.NethelpersRoutingRuleAction"></a>

### NethelpersRoutingRuleAction
NethelpersRoutingRuleAction is a routing rule action.

| Name | Number | Description |
| ---- | ------ | ----------- |
| ROUTING_RULE_ACTION_UNSPEC | 0 |  |
| ROUTING_RULE_ACTION_UNICAST | 1 |  |
| ROUTING_RULE_ACTION_BLACKHOLE | 6 |  |
| ROUTING_RULE_ACTION_UNREACHABLE | 7 |  |
| ROUTING_RULE_ACTION_PROHIBIT | 8 |  |



<a name="talos.resource.definitions.enums.NethelpersRoutingTable"></a>

### NethelpersRoutingTable
NethelpersRoutingTable is a routing table ID.

| Name | Number | Description |
| ---- | ------ | ----------- |
| TABLE_UNSPEC | 0 |  |
| TABLE1 | 1 |  |
| TABLE2 | 2 |  |
| TABLE3 | 3 |  |
| TABLE4 | 4 |  |
| TABLE5 | 5 |  |
| TABLE6 | 6 |  |
| TABLE7 | 7 |  |
| TABLE8 | 8 |  |
| TABLE9 | 9 |  |
| TABLE10 | 10 |  |
| TABLE11 | 11 |  |
| TABLE12 | 12 |  |
| TABLE13 | 13 |  |
| TABLE14 | 14 |  |
| TABLE15 | 15 |  |
| TABLE16 | 16 |  |
| TABLE17 | 17 |  |
| TABLE18 | 18 |  |
| TABLE19 | 19 |  |
| TABLE20 | 20 |  |
| TABLE21 | 21 |  |
| TABLE22 | 22 |  |
| TABLE23 | 23 |  |
| TABLE24 | 24 |  |
| TABLE25 | 25 |  |
| TABLE26 | 26 |  |
| TABLE27 | 27 |  |
| TABLE28 | 28 |  |
| TABLE29 | 29 |  |
| TABLE30 | 30 |  |
| TABLE31 | 31 |  |
| TABLE32 | 32 |  |
| TABLE33 | 33 |  |
| TABLE34 | 34 |  |
| TABLE35 | 35 |  |
| TABLE36 | 36 |  |
| TABLE37 | 37 |  |
| TABLE38 | 38 |  |
| TABLE39 | 39 |  |
| TABLE40 | 40 |  |
| TABLE41 | 41 |  |
| TABLE42 | 42 |  |
| TABLE43 | 43 |  |
| TABLE44 | 44 |  |
| TABLE45 | 45 |  |
| TABLE46 | 46 |  |
| TABLE47 | 47 |  |
| TABLE48 | 48 |  |
| TABLE49 | 49 |  |
| TABLE50 | 50 |  |
| TABLE51 | 51 |  |
| TABLE52 | 52 |  |
| TABLE53 | 53 |  |
| TABLE54 | 54 |  |
| TABLE55 | 55 |  |
| TABLE56 | 56 |  |
| TABLE57 | 57 |  |
| TABLE58 | 58 |  |
| TABLE59 | 59 |  |
| TABLE60 | 60 |  |
| TABLE61 | 61 |  |
| TABLE62 | 62 |  |
| TABLE63 | 63 |  |
| TABLE64 | 64 |  |
| TABLE65 | 65 |  |
| TABLE66 | 66 |  |
| TABLE67 | 67 |  |
| TABLE68 | 68 |  |
| TABLE69 | 69 |  |
| TABLE70 | 70 |  |
| TABLE71 | 71 |  |
| TABLE72 | 72 |  |
| TABLE73 | 73 |  |
| TABLE74 | 74 |  |
| TABLE75 | 75 |  |
| TABLE76 | 76 |  |
| TABLE77 | 77 |  |
| TABLE78 | 78 |  |
| TABLE79 | 79 |  |
| TABLE80 | 80 |  |
| TABLE81 | 81 |  |
| TABLE82 | 82 |  |
| TABLE83 | 83 |  |
| TABLE84 | 84 |  |
| TABLE85 | 85 |  |
| TABLE86 | 86 |  |
| TABLE87 | 87 |  |
| TABLE88 | 88 |  |
| TABLE89 | 89 |  |
| TABLE90 | 90 |  |
| TABLE91 | 91 |  |
| TABLE92 | 92 |  |
| TABLE93 | 93 |  |
| TABLE94 | 94 |  |
| TABLE95 | 95 |  |
| TABLE96 | 96 |  |
| TABLE97 | 97 |  |
| TABLE98 | 98 |  |
| TABLE99 | 99 |  |
| TABLE100 | 100 |  |
| TABLE101 | 101 |  |
| TABLE102 | 102 |  |
| TABLE103 | 103 |  |
| TABLE104 | 104 |  |
| TABLE105 | 105 |  |
| TABLE106 | 106 |  |
| TABLE107 | 107 |  |
| TABLE108 | 108 |  |
| TABLE109 | 109 |  |
| TABLE110 | 110 |  |
| TABLE111 | 111 |  |
| TABLE112 | 112 |  |
| TABLE113 | 113 |  |
| TABLE114 | 114 |  |
| TABLE115 | 115 |  |
| TABLE116 | 116 |  |
| TABLE117 | 117 |  |
| TABLE118 | 118 |  |
| TABLE119 | 119 |  |
| TABLE120 | 120 |  |
| TABLE121 | 121 |  |
| TABLE122 | 122 |  |
| TABLE123 | 123 |  |
| TABLE124 | 124 |  |
| TABLE125 | 125 |  |
| TABLE126 | 126 |  |
| TABLE127 | 127 |  |
| TABLE128 | 128 |  |
| TABLE129 | 129 |  |
| TABLE130 | 130 |  |
| TABLE131 | 131 |  |
| TABLE132 | 132 |  |
| TABLE133 | 133 |  |
| TABLE134 | 134 |  |
| TABLE135 | 135 |  |
| TABLE136 | 136 |  |
| TABLE137 | 137 |  |
| TABLE138 | 138 |  |
| TABLE139 | 139 |  |
| TABLE140 | 140 |  |
| TABLE141 | 141 |  |
| TABLE142 | 142 |  |
| TABLE143 | 143 |  |
| TABLE144 | 144 |  |
| TABLE145 | 145 |  |
| TABLE146 | 146 |  |
| TABLE147 | 147 |  |
| TABLE148 | 148 |  |
| TABLE149 | 149 |  |
| TABLE150 | 150 |  |
| TABLE151 | 151 |  |
| TABLE152 | 152 |  |
| TABLE153 | 153 |  |
| TABLE154 | 154 |  |
| TABLE155 | 155 |  |
| TABLE156 | 156 |  |
| TABLE157 | 157 |  |
| TABLE158 | 158 |  |
| TABLE159 | 159 |  |
| TABLE160 | 160 |  |
| TABLE161 | 161 |  |
| TABLE162 | 162 |  |
| TABLE163 | 163 |  |
| TABLE164 | 164 |  |
| TABLE165 | 165 |  |
| TABLE166 | 166 |  |
| TABLE167 | 167 |  |
| TABLE168 | 168 |  |
| TABLE169 | 169 |  |
| TABLE170 | 170 |  |
| TABLE171 | 171 |  |
| TABLE172 | 172 |  |
| TABLE173 | 173 |  |
| TABLE174 | 174 |  |
| TABLE175 | 175 |  |
| TABLE176 | 176 |  |
| TABLE177 | 177 |  |
| TABLE178 | 178 |  |
| TABLE179 | 179 |  |
| TABLE180 | 180 |  |
| TABLE181 | 181 |  |
| TABLE182 | 182 |  |
| TABLE183 | 183 |  |
| TABLE184 | 184 |  |
| TABLE185 | 185 |  |
| TABLE186 | 186 |  |
| TABLE187 | 187 |  |
| TABLE188 | 188 |  |
| TABLE189 | 189 |  |
| TABLE190 | 190 |  |
| TABLE191 | 191 |  |
| TABLE192 | 192 |  |
| TABLE193 | 193 |  |
| TABLE194 | 194 |  |
| TABLE195 | 195 |  |
| TABLE196 | 196 |  |
| TABLE197 | 197 |  |
| TABLE198 | 198 |  |
| TABLE199 | 199 |  |
| TABLE200 | 200 |  |
| TABLE201 | 201 |  |
| TABLE202 | 202 |  |
| TABLE203 | 203 |  |
| TABLE204 | 204 |  |
| TABLE205 | 205 |  |
| TABLE206 | 206 |  |
| TABLE207 | 207 |  |
| TABLE208 | 208 |  |
| TABLE209 | 209 |  |
| TABLE210 | 210 |  |
| TABLE211 | 211 |  |
| TABLE212 | 212 |  |
| TABLE213 | 213 |  |
| TABLE214 | 214 |  |
| TABLE215 | 215 |  |
| TABLE216 | 216 |  |
| TABLE217 | 217 |  |
| TABLE218 | 218 |  |
| TABLE219 | 219 |  |
| TABLE220 | 220 |  |
| TABLE221 | 221 |  |
| TABLE222 | 222 |  |
| TABLE223 | 223 |  |
| TABLE224 | 224 |  |
| TABLE225 | 225 |  |
| TABLE226 | 226 |  |
| TABLE227 | 227 |  |
| TABLE228 | 228 |  |
| TABLE229 | 229 |  |
| TABLE230 | 230 |  |
| TABLE231 | 231 |  |
| TABLE232 | 232 |  |
| TABLE233 | 233 |  |
| TABLE234 | 234 |  |
| TABLE235 | 235 |  |
| TABLE236 | 236 |  |
| TABLE237 | 237 |  |
| TABLE238 | 238 |  |
| TABLE239 | 239 |  |
| TABLE240 | 240 |  |
| TABLE241 | 241 |  |
| TABLE242 | 242 |  |
| TABLE243 | 243 |  |
| TABLE244 | 244 |  |
| TABLE245 | 245 |  |
| TABLE246 | 246 |  |
| TABLE247 | 247 |  |
| TABLE248 | 248 |  |
| TABLE249 | 249 |  |
| TABLE250 | 250 |  |
| TABLE251 | 251 |  |
| TABLE252 | 252 |  |
| TABLE_DEFAULT | 253 |  |
| TABLE_MAIN | 254 |  |
| TABLE_LOCAL | 255 |  |



<a name="talos.resource.definitions.enums.NethelpersScope"></a>

### NethelpersScope
NethelpersScope is an address scope.

| Name | Number | Description |
| ---- | ------ | ----------- |
| SCOPE_GLOBAL | 0 |  |
| SCOPE_SITE | 200 |  |
| SCOPE_LINK | 253 |  |
| SCOPE_HOST | 254 |  |
| SCOPE_NOWHERE | 255 |  |



<a name="talos.resource.definitions.enums.NethelpersVLANProtocol"></a>

### NethelpersVLANProtocol
NethelpersVLANProtocol is a VLAN protocol.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_VLANPROTOCOL_UNSPECIFIED | 0 |  |
| VLAN_PROTOCOL8021_Q | 33024 |  |
| VLAN_PROTOCOL8021_AD | 34984 |  |



<a name="talos.resource.definitions.enums.NethelpersWOLMode"></a>

### NethelpersWOLMode
NethelpersWOLMode wraps ethtool.WOLMode for YAML marshaling.

| Name | Number | Description |
| ---- | ------ | ----------- |
| NETHELPERS_WOLMODE_UNSPECIFIED | 0 |  |
| WOL_MODE_PHY | 1 |  |
| WOL_MODE_UNICAST | 2 |  |
| WOL_MODE_MULTICAST | 4 |  |
| WOL_MODE_BROADCAST | 8 |  |
| WOL_MODE_MAGIC | 32 |  |
| WOL_MODE_MAGIC_SECURE | 64 |  |
| WOL_MODE_FILTER | 128 |  |



<a name="talos.resource.definitions.enums.NetworkConfigLayer"></a>

### NetworkConfigLayer
NetworkConfigLayer describes network configuration layers, with lowest priority first.

| Name | Number | Description |
| ---- | ------ | ----------- |
| CONFIG_DEFAULT | 0 |  |
| CONFIG_CMDLINE | 1 |  |
| CONFIG_PLATFORM | 2 |  |
| CONFIG_OPERATOR | 3 |  |
| CONFIG_MACHINE_CONFIGURATION | 4 |  |



<a name="talos.resource.definitions.enums.NetworkOperator"></a>

### NetworkOperator
NetworkOperator enumerates Talos network operators.

| Name | Number | Description |
| ---- | ------ | ----------- |
| OPERATOR_DHCP4 | 0 |  |
| OPERATOR_DHCP6 | 1 |  |
| OPERATOR_VIP | 2 |  |
| OPERATOR_LLDP | 3 |  |



<a name="talos.resource.definitions.enums.RuntimeFIPSState"></a>

### RuntimeFIPSState
RuntimeFIPSState describes the current FIPS status.

| Name | Number | Description |
| ---- | ------ | ----------- |
| FIPS_STATE_DISABLED | 0 |  |
| FIPS_STATE_ENABLED | 1 |  |
| FIPS_STATE_STRICT | 2 |  |



<a name="talos.resource.definitions.enums.RuntimeKernelModuleState"></a>

### RuntimeKernelModuleState
RuntimeKernelModuleState represents the operational state of a kernel module.

| Name | Number | Description |
| ---- | ------ | ----------- |
| KERNEL_MODULE_STATE_LIVE | 0 |  |
| KERNEL_MODULE_STATE_LOADING | 1 |  |
| KERNEL_MODULE_STATE_UNLOADING | 2 |  |
| KERNEL_MODULE_STATE_BUILTIN | 3 |  |



<a name="talos.resource.definitions.enums.RuntimeKernelModuleType"></a>

### RuntimeKernelModuleType
RuntimeKernelModuleType represents whether a kernel module is built into the kernel or dynamically loaded.

| Name | Number | Description |
| ---- | ------ | ----------- |
| KERNEL_MODULE_TYPE_UNKNOWN | 0 |  |
| KERNEL_MODULE_TYPE_BUILTIN | 1 |  |
| KERNEL_MODULE_TYPE_DYNAMIC | 2 |  |



<a name="talos.resource.definitions.enums.RuntimeLockdownState"></a>

### RuntimeLockdownState
RuntimeLockdownState describes the current kernel lockdown level.

| Name | Number | Description |
| ---- | ------ | ----------- |
| LOCKDOWN_STATE_NONE | 0 |  |
| LOCKDOWN_STATE_INTEGRITY | 1 |  |
| LOCKDOWN_STATE_CONFIDENTIALITY | 2 |  |



<a name="talos.resource.definitions.enums.RuntimeMachineStage"></a>

### RuntimeMachineStage
RuntimeMachineStage describes the stage of the machine boot/run process.

| Name | Number | Description |
| ---- | ------ | ----------- |
| MACHINE_STAGE_UNKNOWN | 0 |  |
| MACHINE_STAGE_BOOTING | 1 |  |
| MACHINE_STAGE_INSTALLING | 2 |  |
| MACHINE_STAGE_MAINTENANCE | 3 |  |
| MACHINE_STAGE_RUNNING | 4 |  |
| MACHINE_STAGE_REBOOTING | 5 |  |
| MACHINE_STAGE_SHUTTING_DOWN | 6 |  |
| MACHINE_STAGE_RESETTING | 7 |  |
| MACHINE_STAGE_UPGRADING | 8 |  |



<a name="talos.resource.definitions.enums.RuntimeSELinuxState"></a>

### RuntimeSELinuxState
RuntimeSELinuxState describes the current SELinux status.

| Name | Number | Description |
| ---- | ------ | ----------- |
| SE_LINUX_STATE_DISABLED | 0 |  |
| SE_LINUX_STATE_PERMISSIVE | 1 |  |
| SE_LINUX_STATE_ENFORCING | 2 |  |



<a name="talos.resource.definitions.enums.RuntimeUnattendedInstallPhase"></a>

### RuntimeUnattendedInstallPhase
RuntimeUnattendedInstallPhase describes the phase of the unattended install.

| Name | Number | Description |
| ---- | ------ | ----------- |
| UNATTENDED_INSTALL_PHASE_PENDING | 0 |  |
| UNATTENDED_INSTALL_PHASE_INSTALLING | 1 |  |
| UNATTENDED_INSTALL_PHASE_INSTALLED | 2 |  |
| UNATTENDED_INSTALL_PHASE_WAITING_FOR_REBOOT | 3 |  |
| UNATTENDED_INSTALL_PHASE_FAILED | 4 |  |



<a name="talos.resource.definitions.enums.StorageLVMLogicalVolumeType"></a>

### StorageLVMLogicalVolumeType
StorageLVMLogicalVolumeType describes the layout of an LVM logical volume.

| Name | Number | Description |
| ---- | ------ | ----------- |
| LVM_LOGICAL_VOLUME_TYPE_LINEAR | 0 |  |
| LVM_LOGICAL_VOLUME_TYPE_RAID1 | 1 |  |
| LVM_LOGICAL_VOLUME_TYPE_RAID0 | 2 |  |
| LVM_LOGICAL_VOLUME_TYPE_RAID10 | 3 |  |



<a name="talos.resource.definitions.enums.StorageMDArrayPhase"></a>

### StorageMDArrayPhase
StorageMDArrayPhase describes the provisioning/sync state of an MD array.

| Name | Number | Description |
| ---- | ------ | ----------- |
| MD_ARRAY_PHASE_UNKNOWN | 0 |  |
| MD_ARRAY_PHASE_WAITING | 1 |  |
| MD_ARRAY_PHASE_REBUILDING | 2 |  |
| MD_ARRAY_PHASE_READY | 3 |  |
| MD_ARRAY_PHASE_ERROR | 4 |  |
| MD_ARRAY_PHASE_DEGRADED | 5 |  |



<a name="talos.resource.definitions.enums.StorageMDLevel"></a>

### StorageMDLevel
StorageMDLevel describes the RAID level of an MD (software RAID) array.

| Name | Number | Description |
| ---- | ------ | ----------- |
| MD_LEVEL_RAID1 | 0 |  |



<a name="talos.resource.definitions.enums.StorageMDMetadata"></a>

### StorageMDMetadata
StorageMDMetadata describes the on-disk metadata format of an MD (software RAID) array.

| Name | Number | Description |
| ---- | ------ | ----------- |
| MD_METADATA10 | 0 |  |
| MD_METADATA12 | 1 |  |



<a name="talos.resource.definitions.enums.StorageStoragePoolPhase"></a>

### StorageStoragePoolPhase
StorageStoragePoolPhase describes observed pool attachability, not COSI metadata lifecycle.

| Name | Number | Description |
| ---- | ------ | ----------- |
| STORAGE_POOL_PHASE_UNKNOWN | 0 |  |
| STORAGE_POOL_PHASE_NOT_READY | 1 |  |
| STORAGE_POOL_PHASE_READY | 2 |  |
| STORAGE_POOL_PHASE_OBSERVATION_UNAVAILABLE | 3 |  |



<a name="talos.resource.definitions.enums.StorageStoragePoolVolumeCopyPhase"></a>

### StorageStoragePoolVolumeCopyPhase
StorageStoragePoolVolumeCopyPhase describes a copy attempt independently of attachability.

| Name | Number | Description |
| ---- | ------ | ----------- |
| STORAGE_POOL_VOLUME_COPY_PHASE_UNKNOWN | 0 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_WAITING | 1 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_QUEUED | 2 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_RUNNING | 3 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_CANCELLING | 4 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_SUCCEEDED | 5 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_FAILED | 6 |  |
| STORAGE_POOL_VOLUME_COPY_PHASE_SOURCE_REQUIRED | 7 |  |



<a name="talos.resource.definitions.enums.StorageStoragePoolVolumePhase"></a>

### StorageStoragePoolVolumePhase
StorageStoragePoolVolumePhase describes observed volume attachability, not COSI metadata lifecycle.

| Name | Number | Description |
| ---- | ------ | ----------- |
| STORAGE_POOL_VOLUME_PHASE_UNKNOWN | 0 |  |
| STORAGE_POOL_VOLUME_PHASE_NOT_READY | 1 |  |
| STORAGE_POOL_VOLUME_PHASE_READY | 2 |  |
| STORAGE_POOL_VOLUME_PHASE_OBSERVATION_UNAVAILABLE | 3 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/block/block.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/block/block.proto



<a name="talos.resource.definitions.block.BootDiskSpec"></a>

### BootDiskSpec
BootDiskSpec is the spec for BootDisks resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| disk_id | [string](#string) |  |  |
| dev_path | [string](#string) |  |  |






<a name="talos.resource.definitions.block.DeviceSpec"></a>

### DeviceSpec
DeviceSpec is the spec for devices status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [string](#string) |  |  |
| major | [int64](#int64) |  |  |
| minor | [int64](#int64) |  |  |
| partition_name | [string](#string) |  |  |
| partition_number | [int64](#int64) |  |  |
| generation | [int64](#int64) |  | Generation is bumped every time the device might have changed and might need to be re-probed. |
| device_path | [string](#string) |  |  |
| parent | [string](#string) |  | Parent (if set) specifies the parent device ID. |
| secondaries | [string](#string) | repeated | Secondaries (if set) specifies the secondary device IDs.<br><br>E.g. for a LVM volume secondary is a list of blockdevices that the volume consists of. |






<a name="talos.resource.definitions.block.DiscoveredVolumeSpec"></a>

### DiscoveredVolumeSpec
DiscoveredVolumeSpec is the spec for DiscoveredVolumes resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint64](#uint64) |  | Overall size of the probed device (in bytes). |
| sector_size | [uint64](#uint64) |  | Sector size of the device (in bytes). |
| io_size | [uint64](#uint64) |  | Optimal I/O size for the device (in bytes). |
| name | [string](#string) |  |  |
| uuid | [string](#string) |  |  |
| label | [string](#string) |  |  |
| block_size | [uint32](#uint32) |  |  |
| filesystem_block_size | [uint32](#uint32) |  |  |
| probed_size | [uint64](#uint64) |  |  |
| partition_uuid | [string](#string) |  |  |
| partition_type | [string](#string) |  |  |
| partition_label | [string](#string) |  |  |
| partition_index | [uint64](#uint64) |  |  |
| type | [string](#string) |  |  |
| device_path | [string](#string) |  |  |
| parent | [string](#string) |  |  |
| dev_path | [string](#string) |  |  |
| parent_dev_path | [string](#string) |  |  |
| pretty_size | [string](#string) |  |  |
| offset | [uint64](#uint64) |  | Offset of the partition/volume inside Parent device (in bytes). |






<a name="talos.resource.definitions.block.DiscoveredVolumesStatusSpec"></a>

### DiscoveredVolumesStatusSpec
DiscoveredVolumesStatusSpec is the spec for discovered volumes status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | Volume discovery has been completed and the discovered volumes are ready to be used. |






<a name="talos.resource.definitions.block.DiscoveryRefreshRequestSpec"></a>

### DiscoveryRefreshRequestSpec
DiscoveryRefreshRequestSpec is the spec for DiscoveryRefreshRequest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| request | [int64](#int64) |  |  |






<a name="talos.resource.definitions.block.DiscoveryRefreshStatusSpec"></a>

### DiscoveryRefreshStatusSpec
DiscoveryRefreshStatusSpec is the spec for DiscoveryRefreshStatus status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| request | [int64](#int64) |  |  |






<a name="talos.resource.definitions.block.DiskSelector"></a>

### DiskSelector
DiskSelector selects a disk for the volume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| match | [google.api.expr.v1alpha1.CheckedExpr](#google.api.expr.v1alpha1.CheckedExpr) |  |  |
| external | [string](#string) |  |  |






<a name="talos.resource.definitions.block.DiskSpec"></a>

### DiskSpec
DiskSpec is the spec for Disks status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint64](#uint64) |  |  |
| io_size | [uint64](#uint64) |  |  |
| sector_size | [uint64](#uint64) |  |  |
| readonly | [bool](#bool) |  |  |
| model | [string](#string) |  |  |
| serial | [string](#string) |  |  |
| modalias | [string](#string) |  |  |
| wwid | [string](#string) |  |  |
| bus_path | [string](#string) |  |  |
| sub_system | [string](#string) |  |  |
| transport | [string](#string) |  |  |
| rotational | [bool](#bool) |  |  |
| cdrom | [bool](#bool) |  |  |
| dev_path | [string](#string) |  |  |
| pretty_size | [string](#string) |  |  |
| secondary_disks | [string](#string) | repeated | SecondaryDisks (if set) specifies the secondary disk IDs.<br><br>E.g. if the blockdevice secondary is vda5, the secondary disk will be set as vda. This allows to map secondaries between disks ignoring the partitions. |
| uuid | [string](#string) |  |  |
| symlinks | [string](#string) | repeated |  |
| firmware_version | [string](#string) |  |  |
| device_mapper_name | [string](#string) |  | DeviceMapperName, DeviceMapperUUID and DeviceMapperKind identify a device-mapper disk, and are empty for any other disk.<br><br>DeviceMapperKind is one of mpath, lvm, crypt or dm, so that a selector can pick out, say, multipath disks without matching every device-mapper device. |
| device_mapper_uuid | [string](#string) |  |  |
| device_mapper_kind | [string](#string) |  |  |






<a name="talos.resource.definitions.block.EncryptionKey"></a>

### EncryptionKey
EncryptionKey is the spec for volume encryption key.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| slot | [int64](#int64) |  |  |
| type | [talos.resource.definitions.enums.BlockEncryptionKeyType](#talos.resource.definitions.enums.BlockEncryptionKeyType) |  |  |
| static_passphrase | [bytes](#bytes) |  | Only for Type == "static": |
| kms_endpoint | [string](#string) |  | Only for Type == "kms": |
| tpm_check_secureboot_status_on_enroll | [bool](#bool) |  | Only for Type == "tpm": |
| lock_to_state | [bool](#bool) |  |  |
| tpmpc_rs | [int64](#int64) | repeated | Only for Type == "tpm": |
| tpm_pub_key_pc_rs | [int64](#int64) | repeated | Only for Type == "tpm": |






<a name="talos.resource.definitions.block.EncryptionSpec"></a>

### EncryptionSpec
EncryptionSpec is the spec for volume encryption.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| provider | [talos.resource.definitions.enums.BlockEncryptionProviderType](#talos.resource.definitions.enums.BlockEncryptionProviderType) |  |  |
| keys | [EncryptionKey](#talos.resource.definitions.block.EncryptionKey) | repeated |  |
| cipher | [string](#string) |  |  |
| key_size | [uint64](#uint64) |  |  |
| block_size | [uint64](#uint64) |  |  |
| perf_options | [string](#string) | repeated |  |
| allow_discards | [bool](#bool) |  |  |
| key_sync_deferred | [bool](#bool) |  | KeySyncDeferred defers the sync of the key slots with the configured keys: the volume is opened with the configured keys, but the key slots are left as is until the sync is no longer deferred. |






<a name="talos.resource.definitions.block.FSScrubScheduleSpec"></a>

### FSScrubScheduleSpec
FSScrubScheduleSpec is the spec for FSScrubSchedule resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| filesystem | [talos.resource.definitions.enums.BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType) |  | Filesystem is the filesystem type of the volume to be scrubbed. |
| interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | Interval is the scrub interval for the volume. |
| next_scrub | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | NextScrub is the next scheduled scrub time for the volume. |






<a name="talos.resource.definitions.block.FSScrubStatusSpec"></a>

### FSScrubStatusSpec
FSScrubStatusSpec describes status of filesystem scrub jobs.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mountpoint | [string](#string) |  |  |
| interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| time | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |
| duration | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| status | [string](#string) |  |  |






<a name="talos.resource.definitions.block.FilesystemSpec"></a>

### FilesystemSpec
FilesystemSpec is the spec for volume filesystem.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [talos.resource.definitions.enums.BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType) |  | Filesystem type. |
| label | [string](#string) |  | Filesystem label. |
| min_allocation_group_size | [uint64](#uint64) |  | MinAllocationGroupSize is the minimum XFS allocation group size in bytes.<br><br>Zero leaves the mkfs.xfs defaults alone. |






<a name="talos.resource.definitions.block.LocatorSpec"></a>

### LocatorSpec
LocatorSpec is the spec for volume locator.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| match | [google.api.expr.v1alpha1.CheckedExpr](#google.api.expr.v1alpha1.CheckedExpr) |  | Match is a volume locator match expression. |
| disk_match | [google.api.expr.v1alpha1.CheckedExpr](#google.api.expr.v1alpha1.CheckedExpr) |  | DiskMatch is a disk locator match expression. |






<a name="talos.resource.definitions.block.MountRequestSpec"></a>

### MountRequestSpec
MountRequestSpec is the spec for MountRequest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  |  |
| parent_mount_id | [string](#string) |  |  |
| requesters | [string](#string) | repeated |  |
| requester_i_ds | [string](#string) | repeated |  |
| read_only | [bool](#bool) |  |  |
| detached | [bool](#bool) |  |  |
| disable_access_time | [bool](#bool) |  |  |
| secure | [bool](#bool) |  |  |
| no_exec | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.MountSpec"></a>

### MountSpec
MountSpec is the spec for volume mount.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| target_path | [string](#string) |  | Mount path for the volume. |
| selinux_label | [string](#string) |  | SELinux label for the volume. |
| project_quota_support | [bool](#bool) |  | Enable project quota (xfs) for the volume. |
| parent_id | [string](#string) |  | Parent mount request ID. |
| file_mode | [uint32](#uint32) |  | FileMode is the file mode for the mount target. |
| uid | [int64](#int64) |  | UID is the user ID for the mount target. |
| gid | [int64](#int64) |  | GID is the group ID for the mount target. |
| recursive_relabel | [bool](#bool) |  | RecursiveRelabel is the recursive relabel/chown flag for the mount target. |
| bind_target | [string](#string) |  | BindTarget is an optional path on the host to bind-mount the volume onto. |
| parameters | [ParameterSpec](#talos.resource.definitions.block.ParameterSpec) | repeated | Parameters are additional filesystem mount options used when mounting the volume. |
| secure | [bool](#bool) |  | Secure applies MOUNT_ATTR_NOSUID\|NODEV to the mount. |
| no_exec | [bool](#bool) |  | NoExec applies MOUNT_ATTR_NOEXEC to the mount. |






<a name="talos.resource.definitions.block.MountStatusSpec"></a>

### MountStatusSpec
MountStatusSpec is the spec for MountStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| spec | [MountRequestSpec](#talos.resource.definitions.block.MountRequestSpec) |  |  |
| target | [string](#string) |  |  |
| source | [string](#string) |  |  |
| filesystem | [talos.resource.definitions.enums.BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType) |  |  |
| read_only | [bool](#bool) |  |  |
| project_quota_support | [bool](#bool) |  |  |
| encryption_provider | [talos.resource.definitions.enums.BlockEncryptionProviderType](#talos.resource.definitions.enums.BlockEncryptionProviderType) |  |  |
| detached | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.ParameterSpec"></a>

### ParameterSpec
ParameterSpec is a mount parameter.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [talos.resource.definitions.enums.BlockFSParameterType](#talos.resource.definitions.enums.BlockFSParameterType) |  | Type of the parameter. |
| name | [string](#string) |  | Name of the parameter. |
| string | [string](#string) |  | String value of the parameter. |
| binary | [bytes](#bytes) |  | Binary value of the parameter. |






<a name="talos.resource.definitions.block.PartitionSpec"></a>

### PartitionSpec
PartitionSpec is the spec for volume partitioning.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| min_size | [uint64](#uint64) |  | Partition minimum size in bytes. |
| max_size | [uint64](#uint64) |  | Partition maximum size in bytes, if not set, grows to the maximum size. |
| grow | [bool](#bool) |  | Grow the partition automatically to the maximum size. |
| label | [string](#string) |  | Label for the partition. |
| type_uuid | [string](#string) |  | Partition type UUID. |
| relative_max_size | [uint64](#uint64) |  | Partition maximum size (relative), if not set, grows to the maximum size. |
| negative_max_size | [bool](#bool) |  | NegativeMaxSize indicates that MaxSize or RelativeMaxSize represents space to be left free on the device rather than space to consume. |






<a name="talos.resource.definitions.block.ProvisioningSpec"></a>

### ProvisioningSpec
ProvisioningSpec is the spec for volume provisioning.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| disk_selector | [DiskSelector](#talos.resource.definitions.block.DiskSelector) |  | DiskSelector selects a disk for the volume. |
| partition_spec | [PartitionSpec](#talos.resource.definitions.block.PartitionSpec) |  | PartitionSpec describes how to provision the volume (partition type). |
| wave | [int64](#int64) |  | Provisioning wave for the volume.<br><br>Waves are processed sequentially - the volumes in the wave are only provisioned after the previous wave is done. |
| filesystem_spec | [FilesystemSpec](#talos.resource.definitions.block.FilesystemSpec) |  | FilesystemSpec describes how to provision the volume (filesystem type). |






<a name="talos.resource.definitions.block.SMARTAttribute"></a>

### SMARTAttribute
SMARTAttribute is a single ATA SMART attribute.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| name | [string](#string) |  |  |
| current | [uint32](#uint32) |  |  |
| worst | [uint32](#uint32) |  |  |
| threshold | [uint32](#uint32) |  |  |
| raw_value | [uint64](#uint64) |  |  |
| failing | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.SMARTStatusSpec"></a>

### SMARTStatusSpec
SMARTStatusSpec is the spec for SMARTStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| dev_path | [string](#string) |  | DevPath is the path to the block device, e.g. /dev/sda. |
| dev_type | [string](#string) |  | DevType is the SMART device type: "nvme", "sata" or "scsi". |
| healthy | [bool](#bool) |  | Healthy is the overall SMART health verdict computed by Talos. |
| message | [string](#string) |  | Message carries additional details, e.g. why the disk is unhealthy or that the probe was skipped because the disk was in standby. |
| power_state | [string](#string) |  | PowerState reports the disk power mode observed during the last probe, e.g. "active", "idle" or "standby". SMART data is not refreshed while the disk is in standby (to avoid spinning it up). |
| temperature | [uint32](#uint32) |  | Temperature is the disk temperature in degrees Celsius. |
| power_on_hours | [uint64](#uint64) |  |  |
| power_cycles | [uint64](#uint64) |  |  |
| percent_used | [uint32](#uint32) |  | NVMe-specific fields. |
| available_spare | [uint32](#uint32) |  |  |
| critical_warning | [uint32](#uint32) |  |  |
| media_errors | [uint64](#uint64) |  |  |
| attributes | [SMARTAttribute](#talos.resource.definitions.block.SMARTAttribute) | repeated | Attributes is the raw ATA SMART attribute table (empty for NVMe/SCSI). |






<a name="talos.resource.definitions.block.SwapStatusSpec"></a>

### SwapStatusSpec
SwapStatusSpec is the spec for SwapStatuss resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  |  |
| size_bytes | [uint64](#uint64) |  |  |
| size_human | [string](#string) |  |  |
| used_bytes | [uint64](#uint64) |  |  |
| used_human | [string](#string) |  |  |
| priority | [int32](#int32) |  |  |
| type | [string](#string) |  |  |






<a name="talos.resource.definitions.block.SymlinkProvisioningSpec"></a>

### SymlinkProvisioningSpec
SymlinkProvisioningSpec is the spec for volume symlink.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| symlink_target_path | [string](#string) |  | Symlink target path for the volume. |
| force | [bool](#bool) |  | Force symlink creation. |






<a name="talos.resource.definitions.block.SymlinkSpec"></a>

### SymlinkSpec
SymlinkSpec is the spec for Symlinks resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| paths | [string](#string) | repeated |  |






<a name="talos.resource.definitions.block.SystemDiskSpec"></a>

### SystemDiskSpec
SystemDiskSpec is the spec for SystemDisks resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| disk_id | [string](#string) |  |  |
| dev_path | [string](#string) |  |  |






<a name="talos.resource.definitions.block.TPMEncryptionOptionsInfo"></a>

### TPMEncryptionOptionsInfo
TPMEncryptionOptionsInfo is the options for TPM-based encryption.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pc_rs | [int64](#int64) | repeated |  |
| pub_key_pc_rs | [int64](#int64) | repeated |  |






<a name="talos.resource.definitions.block.TrimOptionsSpec"></a>

### TrimOptionsSpec
TrimOptionsSpec is the spec for trim (fstrim) operation options.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| chunk_size | [uint64](#uint64) |  | ChunkSize is the size of the filesystem range trimmed at once (zero means the whole filesystem). |
| chunk_delay | [google.protobuf.Duration](#google.protobuf.Duration) |  | ChunkDelay is the delay between trimming consecutive chunks. |
| min_length | [uint64](#uint64) |  | MinLength is the minimum contiguous free range to discard. |






<a name="talos.resource.definitions.block.UserDiskConfigStatusSpec"></a>

### UserDiskConfigStatusSpec
UserDiskConfigStatusSpec is the spec for UserDiskConfigStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| torn_down | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.VolumeConfigSpec"></a>

### VolumeConfigSpec
VolumeConfigSpec is the spec for VolumeConfig resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| parent_id | [string](#string) |  | Parent volume ID, if set no operations on the volume continue until the parent volume is ready. |
| type | [talos.resource.definitions.enums.BlockVolumeType](#talos.resource.definitions.enums.BlockVolumeType) |  | Volume type. |
| provisioning | [ProvisioningSpec](#talos.resource.definitions.block.ProvisioningSpec) |  | Provisioning configuration (how to provision a volume). |
| locator | [LocatorSpec](#talos.resource.definitions.block.LocatorSpec) |  | How to find a volume. |
| mount | [MountSpec](#talos.resource.definitions.block.MountSpec) |  | Mount options for the volume. |
| encryption | [EncryptionSpec](#talos.resource.definitions.block.EncryptionSpec) |  | Encryption configuration (how to encrypt a volume). |
| symlink | [SymlinkProvisioningSpec](#talos.resource.definitions.block.SymlinkProvisioningSpec) |  | Symlink options for the volume. |
| trim_enabled | [bool](#bool) |  | TrimEnabled indicates whether the volume should be trimmed (fstrim) on a schedule. |
| trim_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | TrimInterval is the resolved interval at which the volume should be trimmed. |
| scrub_enabled | [bool](#bool) |  | ScrubEnabled indicates whether the volume filesystem should be scrubbed on a schedule. |
| scrub_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | ScrubInterval is the resolved period at which the volume filesystem should be scrubbed. |
| trim_options | [TrimOptionsSpec](#talos.resource.definitions.block.TrimOptionsSpec) |  | TrimOptions are the resolved options of the trim operation. |






<a name="talos.resource.definitions.block.VolumeMountRequestSpec"></a>

### VolumeMountRequestSpec
VolumeMountRequestSpec is the spec for VolumeMountRequest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  |  |
| requester | [string](#string) |  |  |
| read_only | [bool](#bool) |  |  |
| detached | [bool](#bool) |  |  |
| disable_access_time | [bool](#bool) |  |  |
| secure | [bool](#bool) |  |  |
| no_exec | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.VolumeMountStatusSpec"></a>

### VolumeMountStatusSpec
VolumeMountStatusSpec is the spec for VolumeMountStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  |  |
| requester | [string](#string) |  |  |
| target | [string](#string) |  |  |
| read_only | [bool](#bool) |  |  |
| detached | [bool](#bool) |  |  |
| disable_access_time | [bool](#bool) |  |  |
| secure | [bool](#bool) |  |  |
| no_exec | [bool](#bool) |  |  |






<a name="talos.resource.definitions.block.VolumeStatusSpec"></a>

### VolumeStatusSpec
VolumeStatusSpec is the spec for VolumeStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| phase | [talos.resource.definitions.enums.BlockVolumePhase](#talos.resource.definitions.enums.BlockVolumePhase) |  |  |
| location | [string](#string) |  | Location is the path to the block device (raw). |
| error_message | [string](#string) |  |  |
| uuid | [string](#string) |  |  |
| partition_uuid | [string](#string) |  |  |
| pre_fail_phase | [talos.resource.definitions.enums.BlockVolumePhase](#talos.resource.definitions.enums.BlockVolumePhase) |  |  |
| parent_location | [string](#string) |  | ParentLocation (if present) is the location of the parent block device for partitions. |
| partition_index | [int64](#int64) |  |  |
| size | [uint64](#uint64) |  |  |
| filesystem | [talos.resource.definitions.enums.BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType) |  | Filesystem is the filesystem type. |
| mount_location | [string](#string) |  | MountLocation is the location to be mounted, might be different from location. |
| encryption_provider | [talos.resource.definitions.enums.BlockEncryptionProviderType](#talos.resource.definitions.enums.BlockEncryptionProviderType) |  | EncryptionProvider is the provider of the encryption which was used to unlock the volume. |
| pretty_size | [string](#string) |  |  |
| encryption_failed_syncs | [string](#string) | repeated | EncryptionFailedSyncs is the list of failed syncs for the volume (per key/provider). |
| mount_spec | [MountSpec](#talos.resource.definitions.block.MountSpec) |  | MountSpec is the mount specification. |
| type | [talos.resource.definitions.enums.BlockVolumeType](#talos.resource.definitions.enums.BlockVolumeType) |  |  |
| configured_encryption_keys | [string](#string) | repeated | ConfiguredEncryptionKeys is the list of configured encryption keys for the volume. |
| symlink_spec | [SymlinkProvisioningSpec](#talos.resource.definitions.block.SymlinkProvisioningSpec) |  | Symlink is the symlink specification. |
| parent_id | [string](#string) |  |  |
| encryption_locked_to_state | [bool](#bool) |  | EncryptionLockedToState indicates if the encryption is locked to STATE partition |
| encryption_slot | [int64](#int64) |  | EncryptionSlot indicates the currently used encryption slot used for decryption. |
| tpm_encryption_options | [TPMEncryptionOptionsInfo](#talos.resource.definitions.block.TPMEncryptionOptionsInfo) |  | TPMEncryptionOptions is the options for TPM-based encryption. |
| encryption_allow_discards | [bool](#bool) |  | EncryptionAllowDiscards indicates whether the encrypted volume passes discards to the underlying device. |
| trim_enabled | [bool](#bool) |  | TrimEnabled indicates whether the volume should be trimmed (fstrim) on a schedule. |
| trim_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | TrimInterval is the resolved interval at which the volume should be trimmed. |
| scrub_enabled | [bool](#bool) |  | ScrubEnabled indicates whether the volume filesystem should be scrubbed on a schedule. |
| scrub_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | ScrubInterval is the resolved period at which the volume filesystem should be scrubbed. |
| trim_options | [TrimOptionsSpec](#talos.resource.definitions.block.TrimOptionsSpec) |  | TrimOptions are the resolved options of the trim operation. |
| grow | [bool](#bool) |  | Grow indicates whether the volume filesystem should be grown to fill the volume.<br><br>The filesystem is grown on mount, and whenever the volume size changes while mounted. |
| encryption_key_sync_pending | [bool](#bool) |  | EncryptionKeySyncPending indicates that the volume was opened, but the key slots were not synced yet with the configured keys. |






<a name="talos.resource.definitions.block.VolumeTrimScheduleSpec"></a>

### VolumeTrimScheduleSpec
VolumeTrimScheduleSpec is the spec for VolumeTrimSchedule resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| filesystem | [talos.resource.definitions.enums.BlockFilesystemType](#talos.resource.definitions.enums.BlockFilesystemType) |  | Filesystem is the filesystem type of the volume to be trimmed. |
| interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | Interval is the trim interval for the volume. |
| next_trim | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | NextTrim is the next scheduled trim time for the volume. |
| options | [TrimOptionsSpec](#talos.resource.definitions.block.TrimOptionsSpec) |  | Options are the options of the trim operation. |






<a name="talos.resource.definitions.block.ZswapStatusSpec"></a>

### ZswapStatusSpec
ZswapStatusSpec is the spec for ZswapStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| total_size_bytes | [uint64](#uint64) |  |  |
| total_size_human | [string](#string) |  |  |
| stored_pages | [uint64](#uint64) |  |  |
| pool_limit_hit | [uint64](#uint64) |  |  |
| reject_reclaim_fail | [uint64](#uint64) |  |  |
| reject_alloc_fail | [uint64](#uint64) |  |  |
| reject_kmemcache_fail | [uint64](#uint64) |  |  |
| reject_compress_fail | [uint64](#uint64) |  |  |
| reject_compress_poor | [uint64](#uint64) |  |  |
| written_back_pages | [uint64](#uint64) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/cluster/cluster.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/cluster/cluster.proto



<a name="talos.resource.definitions.cluster.AffiliateSpec"></a>

### AffiliateSpec
AffiliateSpec describes Affiliate state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| node_id | [string](#string) |  |  |
| addresses | [common.NetIP](#common.NetIP) | repeated |  |
| hostname | [string](#string) |  |  |
| nodename | [string](#string) |  |  |
| operating_system | [string](#string) |  |  |
| machine_type | [talos.resource.definitions.enums.MachineType](#talos.resource.definitions.enums.MachineType) |  |  |
| kube_span | [KubeSpanAffiliateSpec](#talos.resource.definitions.cluster.KubeSpanAffiliateSpec) |  |  |
| control_plane | [ControlPlane](#talos.resource.definitions.cluster.ControlPlane) |  |  |
| topology | [TopologySpec](#talos.resource.definitions.cluster.TopologySpec) |  |  |






<a name="talos.resource.definitions.cluster.ConfigSpec"></a>

### ConfigSpec
ConfigSpec describes Discovery configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| discovery_enabled | [bool](#bool) |  | Deprecated: use ServiceEndpoints instead (configured via DiscoveryServiceConfig documents) |
| registry_kubernetes_enabled | [bool](#bool) |  |  |
| registry_service_enabled | [bool](#bool) |  | Deprecated: enabled via DiscoveryServiceConfig documents instead. |
| service_endpoint | [string](#string) |  | Deprecated: use ServiceEndpoints instead |
| service_endpoint_insecure | [bool](#bool) |  | Deprecated: use ServiceEndpoints instead |
| service_encryption_key | [bytes](#bytes) |  |  |
| service_cluster_id | [string](#string) |  |  |
| service_endpoints | [ServiceEndpoint](#talos.resource.definitions.cluster.ServiceEndpoint) | repeated |  |






<a name="talos.resource.definitions.cluster.ControlPlane"></a>

### ControlPlane
ControlPlane describes ControlPlane data if any.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| api_server_port | [int64](#int64) |  |  |






<a name="talos.resource.definitions.cluster.IdentitySpec"></a>

### IdentitySpec
IdentitySpec describes status of rendered secrets.

Note: IdentitySpec is persisted on disk in the STATE partition,
so YAML serialization should be kept backwards compatible.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| node_id | [string](#string) |  | NodeID is a random value which is persisted across reboots, but it gets reset on wipe. |






<a name="talos.resource.definitions.cluster.InfoSpec"></a>

### InfoSpec
InfoSpec describes cluster information.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cluster_id | [string](#string) |  |  |
| cluster_name | [string](#string) |  |  |






<a name="talos.resource.definitions.cluster.KubeSpanAffiliateSpec"></a>

### KubeSpanAffiliateSpec
KubeSpanAffiliateSpec describes additional information specific for the KubeSpan.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| public_key | [string](#string) |  |  |
| address | [common.NetIP](#common.NetIP) |  |  |
| additional_addresses | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| endpoints | [common.NetIPPort](#common.NetIPPort) | repeated |  |
| exclude_advertised_networks | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |






<a name="talos.resource.definitions.cluster.MemberSpec"></a>

### MemberSpec
MemberSpec describes Member state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| node_id | [string](#string) |  |  |
| addresses | [common.NetIP](#common.NetIP) | repeated |  |
| hostname | [string](#string) |  |  |
| machine_type | [talos.resource.definitions.enums.MachineType](#talos.resource.definitions.enums.MachineType) |  |  |
| operating_system | [string](#string) |  |  |
| control_plane | [ControlPlane](#talos.resource.definitions.cluster.ControlPlane) |  |  |
| topology | [TopologySpec](#talos.resource.definitions.cluster.TopologySpec) |  |  |






<a name="talos.resource.definitions.cluster.NodeTopologySpec"></a>

### NodeTopologySpec
NodeTopologySpec describes the node topology.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| provider | [string](#string) |  |  |
| region | [string](#string) |  |  |
| zone | [string](#string) |  |  |
| label_kubernetes_node | [bool](#bool) |  |  |






<a name="talos.resource.definitions.cluster.ServiceEndpoint"></a>

### ServiceEndpoint
ServiceEndpoint describes a service endpoint for discovery.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| endpoint | [string](#string) |  |  |
| insecure | [bool](#bool) |  |  |






<a name="talos.resource.definitions.cluster.TopologySpec"></a>

### TopologySpec
TopologySpec describes topology data if any.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| provider | [string](#string) |  |  |
| region | [string](#string) |  |  |
| zone | [string](#string) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/containers/containers.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/containers/containers.proto



<a name="talos.resource.definitions.containers.ContainerDependencySpec"></a>

### ContainerDependencySpec
ContainerDependencySpec is a container another one depends on.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| condition | [talos.resource.definitions.enums.ContainersContainerDependencyCondition](#talos.resource.definitions.enums.ContainersContainerDependencyCondition) |  |  |






<a name="talos.resource.definitions.containers.ContainerDependencyStatusSpec"></a>

### ContainerDependencyStatusSpec
ContainerDependencyStatusSpec is the spec for ContainerDependencyStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| waiting_for | [string](#string) | repeated | WaitingFor lists the unmet readiness gates (image, mounts, dependsOn entries). |






<a name="talos.resource.definitions.containers.ContainerDependsOnSpec"></a>

### ContainerDependsOnSpec
ContainerDependsOnSpec is the resolved dependency set.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| paths | [string](#string) | repeated |  |
| networks | [string](#string) | repeated |  |
| time | [bool](#bool) |  |  |
| containers | [ContainerDependencySpec](#talos.resource.definitions.containers.ContainerDependencySpec) | repeated |  |






<a name="talos.resource.definitions.containers.ContainerDeviceSpec"></a>

### ContainerDeviceSpec
ContainerDeviceSpec is a device handed to the container.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kind | [string](#string) |  | Kind is "rawVolume". |
| volume_name | [string](#string) |  | VolumeName is the name of the RawVolumeConfig a rawVolume device refers to, e.g. "data". |
| destination | [string](#string) |  | Destination of the device node inside the container. |






<a name="talos.resource.definitions.containers.ContainerHealthCheckSpec"></a>

### ContainerHealthCheckSpec
ContainerHealthCheckSpec is the resolved health check configuration.

An empty Kind means no health check: health then follows the lifecycle state alone.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kind | [string](#string) |  | Kind is one of "tcp", "http" or "grpc", or empty for no health check. |
| port | [uint32](#uint32) |  | Port on the container's loopback address. |
| path | [string](#string) |  | Path of an HTTP check. |
| grpc_service | [string](#string) |  | GRPCService is the service name of a gRPC check. |
| initial_delay | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| failure_threshold | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.containers.ContainerHealthStatusSpec"></a>

### ContainerHealthStatusSpec
ContainerHealthStatusSpec is the spec for ContainerHealthStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| healthy | [bool](#bool) |  | Healthy is true once a check has passed, and false once failureThreshold consecutive checks failed. |
| message | [string](#string) |  | Message is the error of the last failed check, while unhealthy. |
| last_change | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | LastChange is when Healthy last changed. |






<a name="talos.resource.definitions.containers.ContainerImageSpec"></a>

### ContainerImageSpec
ContainerImageSpec is a resolved container image reference.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ref | [string](#string) |  |  |






<a name="talos.resource.definitions.containers.ContainerImageStatusSpec"></a>

### ContainerImageStatusSpec
ContainerImageStatusSpec is the spec for ContainerImageStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| phase | [talos.resource.definitions.enums.ContainersContainerImagePhase](#talos.resource.definitions.enums.ContainersContainerImagePhase) |  |  |
| image | [string](#string) |  | Image is the reference that was requested, in canonical form. |
| digest | [string](#string) |  | Digest is the resolved digest, set once the pull completes. |
| error | [string](#string) |  | Error is the last pull failure, verbatim. |






<a name="talos.resource.definitions.containers.ContainerInstanceSpecSpec"></a>

### ContainerInstanceSpecSpec
ContainerInstanceSpecSpec is the spec for ContainerInstanceSpec.

It carries a resolved snapshot of everything needed to run one execution, so whatever runs it
never has to re-read the container spec or image status. That keeps the execution independent of
later changes to those inputs: a spec change destroys this instance rather than mutating it.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| container_id | [string](#string) |  | ContainerID is the name of the owning container, i.e. the ContainerSpec ID. |
| generation | [uint64](#uint64) |  | Generation is this instance's sequence number for that container. |
| image | [string](#string) |  | Image is the digest-resolved reference to run. |
| entrypoint | [string](#string) | repeated |  |
| args | [string](#string) | repeated |  |
| working_dir | [string](#string) |  |  |
| run_as | [ContainerRunAsSpec](#talos.resource.definitions.containers.ContainerRunAsSpec) |  |  |
| environment | [string](#string) | repeated |  |
| mounts | [ResolvedMountSpec](#talos.resource.definitions.containers.ResolvedMountSpec) | repeated | Mounts are fully resolved, with host source paths filled in. |
| security | [ContainerSecuritySpec](#talos.resource.definitions.containers.ContainerSecuritySpec) |  |  |
| network | [ContainerNetworkSpec](#talos.resource.definitions.containers.ContainerNetworkSpec) |  |  |
| resources | [ContainerResourcesSpec](#talos.resource.definitions.containers.ContainerResourcesSpec) |  |  |
| devices | [ResolvedDeviceSpec](#talos.resource.definitions.containers.ResolvedDeviceSpec) | repeated | Devices are fully resolved, with host device nodes filled in. |
| stop_timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| execution_hash | [string](#string) |  | ExecutionHash is the ContainerSpec execution hash the instance was created for. |






<a name="talos.resource.definitions.containers.ContainerInstanceStatusSpec"></a>

### ContainerInstanceStatusSpec
ContainerInstanceStatusSpec is the spec for ContainerInstanceStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| container_id | [string](#string) |  | ContainerID is the name of the owning container, i.e. the ContainerSpec ID. |
| generation | [uint64](#uint64) |  | Generation is the reported instance's sequence number for that container. |
| phase | [talos.resource.definitions.enums.ContainersContainerInstancePhase](#talos.resource.definitions.enums.ContainersContainerInstancePhase) |  | Phase is the current execution phase. |
| pid | [uint32](#uint32) |  | PID is the task's process ID while running. |
| exit_code | [int32](#int32) |  | ExitCode is the task's exit code, meaningful only once Phase is ContainerInstancePhaseTerminated. |
| error | [string](#string) |  | Error describes why the task never started or exited abnormally. |
| started_at | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | StartedAt is when the task's process started. |
| finished_at | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | FinishedAt is when the task stopped running. |
| refused | [bool](#bool) |  | Refused is set when Talos didn't start the instance because the mounts or devices it was created with are out of date. It says nothing about the container itself. |
| error_last_log | [string](#string) |  | ErrorLastLog is the last log line(s) the task wrote before it failed. |






<a name="talos.resource.definitions.containers.ContainerLifecycleSpec"></a>

### ContainerLifecycleSpec
ContainerLifecycleSpec is the spec for ContainerLifecycle.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| shutdown_deadline | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | ShutdownDeadline is set when the resource is torn down: all containers have to be stopped by then. |






<a name="talos.resource.definitions.containers.ContainerMountSpec"></a>

### ContainerMountSpec
ContainerMountSpec is a resolved mount.

Exactly one of VolumeName, Tmpfs or HostPath describes the source; Kind says which.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kind | [string](#string) |  | Kind is one of "volume", "tmpfs" or "hostPath". |
| source | [string](#string) |  | Source is the host path for a hostPath mount. |
| destination | [string](#string) |  | Destination inside the container. |
| size | [uint64](#uint64) |  | Size of a tmpfs mount, in bytes; zero means the kernel default. |
| options | [string](#string) | repeated | Options with the writable default already applied. |
| volume_name | [string](#string) |  | VolumeName is the name of the user, existing or external volume a volume mount refers to, e.g. "web-content". |






<a name="talos.resource.definitions.containers.ContainerMountStatusSpec"></a>

### ContainerMountStatusSpec
ContainerMountStatusSpec is the spec for ContainerMountStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | Ready is true once every mount the container declares is available. |
| mounts | [ResolvedMountSpec](#talos.resource.definitions.containers.ResolvedMountSpec) | repeated | Mounts are the resolved mounts, with host source paths filled in. Only meaningful when Ready. |
| error | [string](#string) |  | Error describes why the mounts are not ready. |
| devices | [ResolvedDeviceSpec](#talos.resource.definitions.containers.ResolvedDeviceSpec) | repeated | Devices are the resolved devices, with host device nodes filled in. Only meaningful when Ready. |






<a name="talos.resource.definitions.containers.ContainerNetworkInterfaceSpec"></a>

### ContainerNetworkInterfaceSpec
ContainerNetworkInterfaceSpec is a container interface connected to a host bridge.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| link | [string](#string) |  |  |
| addresses | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| routes | [ContainerRouteSpec](#talos.resource.definitions.containers.ContainerRouteSpec) | repeated |  |






<a name="talos.resource.definitions.containers.ContainerNetworkSpec"></a>

### ContainerNetworkSpec
ContainerNetworkSpec is the resolved network configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host_network | [bool](#bool) |  | HostNetwork shares the host network namespace instead of creating an empty one. |
| interfaces | [ContainerNetworkInterfaceSpec](#talos.resource.definitions.containers.ContainerNetworkInterfaceSpec) | repeated | Interfaces are connected to host bridges, in the container's own network namespace. |






<a name="talos.resource.definitions.containers.ContainerNetworkStatusSpec"></a>

### ContainerNetworkStatusSpec
ContainerNetworkStatusSpec is the spec for ContainerNetworkStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | Ready is true once every host link the container's interfaces connect to is ready. |
| links | [string](#string) | repeated | Links are the host links that were checked, in interface order.<br><br>Readers compare them against the spec's interfaces to tell whether the status is stale. |
| waiting_for | [string](#string) | repeated | WaitingFor lists the links that are not ready yet, e.g. "link: br0". |






<a name="talos.resource.definitions.containers.ContainerResourcesSpec"></a>

### ContainerResourcesSpec
ContainerResourcesSpec is the resolved cgroup configuration, in bytes and millicores.

Zero means unset, which for a limit means unlimited. The swap limit is a pointer because zero is
meaningful there: it keeps the container out of swap, while nil leaves swap unlimited.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| memory_limit | [uint64](#uint64) |  |  |
| cpu_limit | [uint64](#uint64) |  |  |
| swap_limit | [uint64](#uint64) |  |  |






<a name="talos.resource.definitions.containers.ContainerRestartSpec"></a>

### ContainerRestartSpec
ContainerRestartSpec describes how a container is restarted after it exits.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| policy | [talos.resource.definitions.enums.ContainersContainerRestartPolicy](#talos.resource.definitions.enums.ContainersContainerRestartPolicy) |  |  |
| max_retries | [uint32](#uint32) | optional | MaxRetries is how many times a failed container is restarted at most; nil is unlimited. |
| delay | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| max_delay | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |






<a name="talos.resource.definitions.containers.ContainerRouteSpec"></a>

### ContainerRouteSpec
ContainerRouteSpec is a route via a container interface.

If destination is unset, the route is a default route.
If gateway is unset, the route is on-link (no next hop).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| destination | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| gateway | [common.NetIP](#common.NetIP) |  |  |






<a name="talos.resource.definitions.containers.ContainerRunAsSpec"></a>

### ContainerRunAsSpec
ContainerRunAsSpec is the resolved uid/gid override.

Nil means use the image's own USER for that half.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uid | [uint32](#uint32) |  |  |
| gid | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.containers.ContainerRunStatusSpec"></a>

### ContainerRunStatusSpec
ContainerRunStatusSpec is the spec for ContainerRunStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| execution_hash | [string](#string) |  | ExecutionHash is the ContainerSpec execution hash the counters are for. |
| next_generation | [uint64](#uint64) |  | NextGeneration is the generation of the next instance. |
| restarts | [uint32](#uint32) |  | Restarts is the number of restarts since the execution hash or the restart policy last changed. |
| backoff_step | [uint32](#uint32) |  | BackoffStep is how many times the restart delay has doubled. |
| restarted_generation | [uint64](#uint64) |  | RestartedGeneration is the generation whose restart has been charged, if Restarted. |
| restarted | [bool](#bool) |  |  |
| policy | [talos.resource.definitions.enums.ContainersContainerRestartPolicy](#talos.resource.definitions.enums.ContainersContainerRestartPolicy) |  | Policy is the restart policy the restarts were counted under. |
| finished_generation | [uint64](#uint64) |  | FinishedGeneration is the generation of the finished instance FinishedState is the outcome of. |
| finished_state | [talos.resource.definitions.enums.ContainersContainerState](#talos.resource.definitions.enums.ContainersContainerState) |  | FinishedState is what InstanceController decided for that instance: exited while it is restarted, succeeded or failed when it is not. It is published so that what reports the state of the container doesn't decide it again. |






<a name="talos.resource.definitions.containers.ContainerSecuritySpec"></a>

### ContainerSecuritySpec
ContainerSecuritySpec is the resolved security posture.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| privileged | [bool](#bool) |  | Privileged grants all grantable capabilities and all devices, and mounts sysfs read-write. |
| capabilities_add | [string](#string) | repeated |  |
| capabilities_drop | [string](#string) | repeated |  |
| machined_access | [bool](#bool) |  | MachinedAccess publishes the container's PID as a ServicePID resource and mounts the machined API socket into the container. |
| seccomp_unconfined | [bool](#bool) |  | SeccompUnconfined applies no seccomp filter instead of the default profile. |
| se_linux_level | [string](#string) |  | SELinuxLevel is the MCS level the container runs at, stable across restarts so that it keeps access to the files it writes; empty when containers run without categories. |
| seccomp_localhost_profile | [string](#string) |  | SeccompLocalhostProfile is the name of the seccomp profile applied instead of the default one; empty when the default profile applies, or none at all. |
| seccomp_localhost_profile_content | [string](#string) |  | SeccompLocalhostProfileContent is the seccomp profile named by SeccompLocalhostProfile, as JSON in the OCI runtime-spec LinuxSeccomp format. Carrying the content rather than only the name makes an edit of the profile change the spec, which restarts the container. |
| read_only_root_fs | [bool](#bool) |  | ReadOnlyRootFS mounts the container's rootfs read-only. Independent of Privileged, which alone decides whether sysfs is writable. |






<a name="talos.resource.definitions.containers.ContainerSpecSpec"></a>

### ContainerSpecSpec
ContainerSpecSpec is the spec for ContainerSpec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [ContainerImageSpec](#talos.resource.definitions.containers.ContainerImageSpec) |  | Image is the OCI reference in canonical form, already normalized by ContainerConfigController. |
| entrypoint | [string](#string) | repeated |  |
| args | [string](#string) | repeated |  |
| working_dir | [string](#string) |  |  |
| run_as | [ContainerRunAsSpec](#talos.resource.definitions.containers.ContainerRunAsSpec) |  |  |
| environment | [string](#string) | repeated |  |
| mounts | [ContainerMountSpec](#talos.resource.definitions.containers.ContainerMountSpec) | repeated |  |
| security | [ContainerSecuritySpec](#talos.resource.definitions.containers.ContainerSecuritySpec) |  |  |
| network | [ContainerNetworkSpec](#talos.resource.definitions.containers.ContainerNetworkSpec) |  |  |
| resources | [ContainerResourcesSpec](#talos.resource.definitions.containers.ContainerResourcesSpec) |  |  |
| depends_on | [ContainerDependsOnSpec](#talos.resource.definitions.containers.ContainerDependsOnSpec) |  |  |
| devices | [ContainerDeviceSpec](#talos.resource.definitions.containers.ContainerDeviceSpec) | repeated |  |
| stop_timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| restart | [ContainerRestartSpec](#talos.resource.definitions.containers.ContainerRestartSpec) |  |  |
| health_check | [ContainerHealthCheckSpec](#talos.resource.definitions.containers.ContainerHealthCheckSpec) |  | HealthCheck probes the running container. It is not part of the execution hash: changing it re-targets the probe of the running instance rather than replacing the instance. |






<a name="talos.resource.definitions.containers.ContainerStatusSpec"></a>

### ContainerStatusSpec
ContainerStatusSpec is the spec for ContainerStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| state | [talos.resource.definitions.enums.ContainersContainerState](#talos.resource.definitions.enums.ContainersContainerState) |  | State is the fine-grained lifecycle position, derived from the newest instance. |
| health | [talos.resource.definitions.enums.ContainersContainerHealth](#talos.resource.definitions.enums.ContainersContainerHealth) |  | Health is the coarse user-facing status. |
| image | [string](#string) |  | Image is the resolved digest once the pull completes, otherwise the requested reference. |
| pid | [uint32](#uint32) |  | PID of the running task; zero when not running. |
| exit_code | [int32](#int32) |  | ExitCode of the last task exit. |
| restart_count | [uint64](#uint64) |  | RestartCount is the number of restarts since the configuration of the container last changed. |
| error | [string](#string) |  | Error is the last failure, verbatim, from whichever stage produced it. |
| waiting_for | [string](#string) | repeated | WaitingFor lists the unmet readiness gates (image, mounts, dependsOn entries) while State is pending. |
| generation | [uint64](#uint64) |  | Generation is the generation of the newest instance. |
| error_last_log | [string](#string) |  | ErrorLastLog is the last log line(s) the task wrote before it failed, if Error comes from the task. |






<a name="talos.resource.definitions.containers.ResolvedDeviceSpec"></a>

### ResolvedDeviceSpec
ResolvedDeviceSpec is a device with its host-side device node resolved.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kind | [string](#string) |  |  |
| source | [string](#string) |  | Source is the device node on the host, e.g. "/dev/sdb1", or "/dev/dm-0" for an encrypted volume. |
| destination | [string](#string) |  |  |
| volume_id | [string](#string) |  | VolumeID is the block volume ID of a rawVolume device, e.g. "r-data". |
| volume_name | [string](#string) |  | VolumeName is the name of the RawVolumeConfig a rawVolume device refers to. |






<a name="talos.resource.definitions.containers.ResolvedMountSpec"></a>

### ResolvedMountSpec
ResolvedMountSpec is a mount with its host-side source resolved.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kind | [string](#string) |  |  |
| source | [string](#string) |  | Source is the host path to bind from; empty for tmpfs. |
| destination | [string](#string) |  |  |
| size | [uint64](#uint64) |  |  |
| options | [string](#string) | repeated |  |
| volume_id | [string](#string) |  | VolumeID is the block volume ID of a volume mount, e.g. "u-web-content"; empty for tmpfs and hostPath. |
| volume_name | [string](#string) |  | VolumeName is the name of the user, existing or external volume a volume mount refers to; empty for tmpfs and hostPath. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/cri/cri.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/cri/cri.proto



<a name="talos.resource.definitions.cri.BaseRuntimeSpecConfigSpec"></a>

### BaseRuntimeSpecConfigSpec
BaseRuntimeSpecConfigSpec describes an OCI runtime spec configuration source.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| object | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |






<a name="talos.resource.definitions.cri.CustomizationConfigSpec"></a>

### CustomizationConfigSpec
CustomizationConfigSpec describes one CRI customization fragment.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| content | [string](#string) |  |  |






<a name="talos.resource.definitions.cri.ImageCacheConfigSpec"></a>

### ImageCacheConfigSpec
ImageCacheConfigSpec represents the ImageCacheConfig.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| status | [talos.resource.definitions.enums.CriImageCacheStatus](#talos.resource.definitions.enums.CriImageCacheStatus) |  |  |
| roots | [string](#string) | repeated |  |
| copy_status | [talos.resource.definitions.enums.CriImageCacheCopyStatus](#talos.resource.definitions.enums.CriImageCacheCopyStatus) |  |  |






<a name="talos.resource.definitions.cri.RegistriesConfigSpec"></a>

### RegistriesConfigSpec
RegistriesConfigSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| registry_mirrors | [RegistriesConfigSpec.RegistryMirrorsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryMirrorsEntry) | repeated |  |
| registry_auths | [RegistriesConfigSpec.RegistryAuthsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryAuthsEntry) | repeated |  |
| registry_tl_ss | [RegistriesConfigSpec.RegistryTlSsEntry](#talos.resource.definitions.cri.RegistriesConfigSpec.RegistryTlSsEntry) | repeated |  |
| image_pull_destination_policy_report_only | [bool](#bool) |  | ImagePullDestinationPolicyReportOnly disables the enforcement of the destination policy, so the zero value is the strict mode. |






<a name="talos.resource.definitions.cri.RegistriesConfigSpec.RegistryAuthsEntry"></a>

### RegistriesConfigSpec.RegistryAuthsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [RegistryAuthConfig](#talos.resource.definitions.cri.RegistryAuthConfig) |  |  |






<a name="talos.resource.definitions.cri.RegistriesConfigSpec.RegistryMirrorsEntry"></a>

### RegistriesConfigSpec.RegistryMirrorsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [RegistryMirrorConfig](#talos.resource.definitions.cri.RegistryMirrorConfig) |  |  |






<a name="talos.resource.definitions.cri.RegistriesConfigSpec.RegistryTlSsEntry"></a>

### RegistriesConfigSpec.RegistryTlSsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [RegistryTLSConfig](#talos.resource.definitions.cri.RegistryTLSConfig) |  |  |






<a name="talos.resource.definitions.cri.RegistryAuthConfig"></a>

### RegistryAuthConfig
RegistryAuthConfig specifies authentication configuration for a registry.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| registry_username | [string](#string) |  |  |
| registry_password | [string](#string) |  |  |
| registry_auth | [string](#string) |  |  |
| registry_identity_token | [string](#string) |  |  |






<a name="talos.resource.definitions.cri.RegistryEndpointConfig"></a>

### RegistryEndpointConfig
RegistryEndpointConfig represents a single registry endpoint.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint_endpoint | [string](#string) |  |  |
| endpoint_override_path | [bool](#bool) |  |  |






<a name="talos.resource.definitions.cri.RegistryMirrorConfig"></a>

### RegistryMirrorConfig
RegistryMirrorConfig represents mirror configuration for a registry.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mirror_endpoints | [RegistryEndpointConfig](#talos.resource.definitions.cri.RegistryEndpointConfig) | repeated |  |
| mirror_skip_fallback | [bool](#bool) |  |  |






<a name="talos.resource.definitions.cri.RegistryTLSConfig"></a>

### RegistryTLSConfig
RegistryTLSConfig specifies TLS config for HTTPS registries.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tls_client_identity | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| tlsca | [bytes](#bytes) |  |  |
| tls_insecure_skip_verify | [bool](#bool) |  |  |






<a name="talos.resource.definitions.cri.SeccompProfileSpec"></a>

### SeccompProfileSpec
SeccompProfileSpec represents the SeccompProfile.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| value | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/etcd/etcd.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/etcd/etcd.proto



<a name="talos.resource.definitions.etcd.ArgValues"></a>

### ArgValues
ArgValues represents values for a command line argument which can be specified multiple times.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| values | [string](#string) | repeated |  |






<a name="talos.resource.definitions.etcd.BootstrapRequestSpec"></a>

### BootstrapRequestSpec
BootstrapRequestSpec describes the etcd bootstrap request.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| recover_from_snapshot | [bool](#bool) |  | RecoverFromSnapshot requests to recover the etcd data from the previously uploaded snapshot. |
| recover_skip_hash_check | [bool](#bool) |  | RecoverSkipHashCheck skips the integrity check of the snapshot on recovery. |






<a name="talos.resource.definitions.etcd.ClientSpecSpec"></a>

### ClientSpecSpec
ClientSpecSpec describes the etcd client configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated | AcceptedCAs is the list of CA certificates the etcd client trusts. |
| certificate | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  | Certificate is the etcd client certificate (with the key). |
| local_endpoints | [string](#string) | repeated | LocalEndpoints is the list of endpoints (host:port) of the etcd member running on this machine. |
| cluster_endpoints | [string](#string) | repeated | ClusterEndpoints is the list of endpoints (host:port) of the etcd members across the cluster.<br><br>The endpoints are the discovered control plane machines, so it is not guaranteed that etcd is running on each of them. The list is empty until the control plane machines are discovered. |






<a name="talos.resource.definitions.etcd.ConfigSpec"></a>

### ConfigSpec
ConfigSpec describes (some) configuration settings of etcd.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| advertise_valid_subnets | [string](#string) | repeated |  |
| advertise_exclude_subnets | [string](#string) | repeated |  |
| image | [string](#string) |  |  |
| listen_valid_subnets | [string](#string) | repeated |  |
| listen_exclude_subnets | [string](#string) | repeated |  |
| extra_args | [ConfigSpec.ExtraArgsEntry](#talos.resource.definitions.etcd.ConfigSpec.ExtraArgsEntry) | repeated |  |






<a name="talos.resource.definitions.etcd.ConfigSpec.ExtraArgsEntry"></a>

### ConfigSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.etcd.ArgValues) |  |  |






<a name="talos.resource.definitions.etcd.LaunchSpecSpec"></a>

### LaunchSpecSpec
LaunchSpecSpec describes the way etcd is started.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| initial_cluster_state | [string](#string) |  | InitialClusterState is the value of the etcd `--initial-cluster-state` flag. |
| initial_cluster | [string](#string) |  | InitialCluster is the value of the etcd `--initial-cluster` flag.<br><br>It is empty if etcd already has the data (so the flag is not used), or if the initial cluster is supplied in the extra arguments. |
| initial_advertise_peer_ur_ls | [string](#string) | repeated | InitialAdvertisePeerURLs is the value of the etcd `--initial-advertise-peer-urls` flag.<br><br>It is set along with the InitialCluster, as the two should match: these are the peer URLs of this member at the moment it was decided how to launch etcd. If it is empty, the current advertised addresses are used. |






<a name="talos.resource.definitions.etcd.MemberSpec"></a>

### MemberSpec
MemberSpec holds information about an etcd member.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| member_id | [string](#string) |  |  |






<a name="talos.resource.definitions.etcd.MembershipSpecSpec"></a>

### MembershipSpecSpec
MembershipSpecSpec describes the etcd member with respect to the etcd cluster membership.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name is the name of the etcd member. |
| advertised_addresses | [common.NetIP](#common.NetIP) | repeated | AdvertisedAddresses is the list of addresses the etcd member advertises to the cluster. |
| manual_initial_cluster | [bool](#bool) |  | ManualInitialCluster is set if the etcd initial cluster is supplied in the etcd extra arguments, so the cluster membership is managed outside of Talos. |
| init_node | [bool](#bool) |  | InitNode is set if the machine is of type init. |
| auto_bootstrap | [bool](#bool) |  | AutoBootstrap is set if the machine should bootstrap the etcd cluster on its own if it has no etcd data. |






<a name="talos.resource.definitions.etcd.MembershipStatusSpec"></a>

### MembershipStatusSpec
MembershipStatusSpec describes the status of the etcd cluster membership.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| phase | [talos.resource.definitions.enums.EtcdMembershipPhase](#talos.resource.definitions.enums.EtcdMembershipPhase) |  | Phase is the current phase of the etcd membership. |
| member_id | [string](#string) |  | MemberID is the etcd member ID of this machine, if it is known. |
| error | [string](#string) |  | Error is the last error encountered while driving the membership to the desired state. |






<a name="talos.resource.definitions.etcd.PKIStatusSpec"></a>

### PKIStatusSpec
PKIStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| version | [string](#string) |  |  |
| ca_fingerprint | [string](#string) |  | CAFingerprint is the fingerprint of the set of the etcd CAs (the issuing CA and the accepted CAs) the PKI was rendered with. |
| issuing_ca_fingerprint | [string](#string) |  | IssuingCAFingerprint is the fingerprint of the etcd CA which issued the rendered certificates. |






<a name="talos.resource.definitions.etcd.ServiceSpecSpec"></a>

### ServiceSpecSpec
ServiceSpecSpec describes the image and the arguments of the etcd service.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  | Image is the etcd container image reference. |
| args | [string](#string) | repeated | Args is the full list of the etcd command line arguments. |
| advertise_overrides | [string](#string) | repeated | AdvertiseOverrides is the list of the etcd arguments with the advertised URLs which are set explicitly via the extra arguments (and not derived from the addresses of the machine). |
| ca_fingerprint | [string](#string) |  | CAFingerprint is the fingerprint of the set of the etcd CAs (the issuing CA and the accepted CAs) etcd was started with.<br><br>etcd loads the trusted CAs only on start, so it is restarted when the set of the CAs changes. |






<a name="talos.resource.definitions.etcd.SpecSpec"></a>

### SpecSpec
SpecSpec describes (some) Specuration settings of etcd.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| advertised_addresses | [common.NetIP](#common.NetIP) | repeated |  |
| image | [string](#string) |  |  |
| listen_peer_addresses | [common.NetIP](#common.NetIP) | repeated |  |
| listen_client_addresses | [common.NetIP](#common.NetIP) | repeated |  |
| extra_args | [SpecSpec.ExtraArgsEntry](#talos.resource.definitions.etcd.SpecSpec.ExtraArgsEntry) | repeated |  |






<a name="talos.resource.definitions.etcd.SpecSpec.ExtraArgsEntry"></a>

### SpecSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.etcd.ArgValues) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/extensions/extensions.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/extensions/extensions.proto



<a name="talos.resource.definitions.extensions.Compatibility"></a>

### Compatibility
Compatibility describes extension compatibility.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| talos | [Constraint](#talos.resource.definitions.extensions.Constraint) |  |  |






<a name="talos.resource.definitions.extensions.Constraint"></a>

### Constraint
Constraint describes compatibility constraint.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| version | [string](#string) |  |  |






<a name="talos.resource.definitions.extensions.Layer"></a>

### Layer
Layer defines overlay mount layer.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| metadata | [Metadata](#talos.resource.definitions.extensions.Metadata) |  |  |






<a name="talos.resource.definitions.extensions.Metadata"></a>

### Metadata
Metadata describes base extension metadata.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| version | [string](#string) |  |  |
| author | [string](#string) |  |  |
| description | [string](#string) |  |  |
| compatibility | [Compatibility](#talos.resource.definitions.extensions.Compatibility) |  |  |
| extra_info | [string](#string) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/files/files.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/files/files.proto



<a name="talos.resource.definitions.files.EtcFileSpecSpec"></a>

### EtcFileSpecSpec
EtcFileSpecSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| contents | [bytes](#bytes) |  |  |
| mode | [uint32](#uint32) |  |  |
| selinux_label | [string](#string) |  |  |






<a name="talos.resource.definitions.files.EtcFileStatusSpec"></a>

### EtcFileStatusSpec
EtcFileStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| spec_version | [string](#string) |  |  |






<a name="talos.resource.definitions.files.InlineDataVolumeMountRequestSpec"></a>

### InlineDataVolumeMountRequestSpec
InlineDataVolumeMountRequestSpec describes a read-only bind of an inline data volume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_name | [string](#string) |  | VolumeName is the name of the InlineDataVolumeConfig document. |
| requester | [string](#string) |  | Requester is the consumer of the bind. |






<a name="talos.resource.definitions.files.InlineDataVolumeMountStatusSpec"></a>

### InlineDataVolumeMountStatusSpec
InlineDataVolumeMountStatusSpec describes a read-only bind of an inline data volume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_name | [string](#string) |  | VolumeName is the name of the InlineDataVolumeConfig document. |
| target | [string](#string) |  | Target is the host path of the read-only bind. |
| contents_hash | [string](#string) |  | ContentsHash is the hash of the most recently rendered files. |
| device | [uint64](#uint64) |  | Device is the device number of the bound filesystem. |






<a name="talos.resource.definitions.files.InlineDataVolumeStatusSpec"></a>

### InlineDataVolumeStatusSpec
InlineDataVolumeStatusSpec describes the rendered files of an inline data volume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  | VolumeID is the ID of the volume holding the files. |
| contents_hash | [string](#string) |  | ContentsHash is the hash of the rendered files. |
| files | [int64](#int64) |  | Files is the number of rendered files. |
| device | [uint64](#uint64) |  | Device is the device number of the filesystem holding the files. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/hardware/hardware.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/hardware/hardware.proto



<a name="talos.resource.definitions.hardware.BMCDeviceSpec"></a>

### BMCDeviceSpec
BMCDeviceSpec describes a BMC as reported over the local IPMI interface.

The identity fields come from Get Device ID, the network configuration from
Get LAN Configuration Parameters. Network configuration is best-effort: a BMC
with no LAN channel configured (or one which doesn't implement the commands)
yields the identity fields only.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| manufacturer_id | [uint32](#uint32) |  | ManufacturerID is the IANA enterprise number of the BMC vendor (e.g. 674 for Dell). |
| manufacturer | [string](#string) |  | Manufacturer is the vendor name resolved from ManufacturerID, empty if the vendor is not known. |
| product_id | [uint32](#uint32) |  | ProductID is the vendor-specific product identifier of the BMC. |
| firmware_version | [string](#string) |  | FirmwareVersion is the BMC firmware revision, e.g. `7.10`. |
| ipmi_version | [string](#string) |  | IPMIVersion is the IPMI specification version supported by the BMC, e.g. `2.0`. |
| channel | [uint32](#uint32) |  | Channel is the IPMI LAN channel the network configuration was read from. |
| address | [common.NetIPPrefix](#common.NetIPPrefix) |  | Address is the BMC IP address with its subnet mask. |
| gateway | [common.NetIP](#common.NetIP) |  | Gateway is the BMC default gateway. |
| hardware_addr | [bytes](#bytes) |  | HardwareAddr is the MAC address of the BMC LAN interface. |






<a name="talos.resource.definitions.hardware.CPUCoreSpec"></a>

### CPUCoreSpec
CPUCoreSpec represents a single CPU core as seen by the Linux kernel.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| socket | [string](#string) |  | Socket is the physical package (socket) identifier the core belongs to. |
| core_id | [string](#string) |  | CoreID is the core identifier within the socket. |
| logical_cp_us | [uint32](#uint32) | repeated | LogicalCPUs is the sorted list of logical CPU (hardware thread) numbers belonging to this core. |
| vendor_id | [string](#string) |  | VendorID is the CPU vendor identifier (e.g. `GenuineIntel`, `AuthenticAMD`). |
| cpu_family | [string](#string) |  | CPUFamily is the CPU family. |
| model | [string](#string) |  | Model is the CPU model number. |
| model_name | [string](#string) |  | ModelName is the human-readable CPU model name. |
| stepping | [string](#string) |  | Stepping is the CPU stepping. |
| microcode | [string](#string) |  | Microcode is the microcode revision. |
| cache_size | [string](#string) |  | CacheSize is the CPU cache size as reported by the kernel (e.g. `512 KB`). |
| cores_per_socket | [uint32](#uint32) |  | CoresPerSocket is the number of cores in the socket this core belongs to. |
| threads_per_socket | [uint32](#uint32) |  | ThreadsPerSocket is the number of logical CPUs (siblings) in the socket this core belongs to. |
| flags | [string](#string) | repeated | Flags is the list of CPU feature flags. |
| bugs | [string](#string) | repeated | Bugs is the list of known CPU bugs. |
| bogo_mips | [double](#double) |  | BogoMips is the kernel BogoMips measurement for the core. |
| address_sizes | [string](#string) |  | AddressSizes describes the physical and virtual address sizes. |






<a name="talos.resource.definitions.hardware.CPUScalingSpecSpec"></a>

### CPUScalingSpecSpec
CPUScalingSpecSpec describes the cpufreq settings requested for a policy.

An empty field leaves that attribute alone.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| governor | [string](#string) |  | Governor is the scaling governor to set. |
| energy_performance_preference | [string](#string) |  | EnergyPerformancePreference is the energy performance preference to set. |
| min_frequency_khz | [uint64](#uint64) |  | MinFrequencyKhz is the lower bound of the frequency window to set, in kHz. |
| max_frequency_khz | [uint64](#uint64) |  | MaxFrequencyKhz is the upper bound of the frequency window to set, in kHz. |
| config_name | [string](#string) |  | ConfigName is the CPUScalingConfig document these settings came from. |






<a name="talos.resource.definitions.hardware.CPUScalingStatusSpec"></a>

### CPUScalingStatusSpec
CPUScalingStatusSpec describes a cpufreq policy: which CPUs it drives, what its driver supports,
and the governor, energy performance preference and frequency limits currently in effect.

Only values which are stable unless something sets them are reported. The current and requested
frequencies are left out: the kernel moves them continuously, and reporting them would rewrite
this resource on every read.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| driver | [string](#string) |  | Driver is the cpufreq scaling driver backing the policy (e.g. `intel_pstate`, `intel_cpufreq`, `acpi-cpufreq`). |
| affected_cp_us | [uint32](#uint32) | repeated | AffectedCPUs is the sorted list of online logical CPUs whose frequency this policy controls. |
| related_cp_us | [uint32](#uint32) | repeated | RelatedCPUs is the sorted list of all logical CPUs belonging to this policy, online or not. |
| available_governors | [string](#string) | repeated | AvailableGovernors is the list of scaling governors the driver offers for this policy. |
| available_ep_ps | [string](#string) | repeated | AvailableEPPs is the list of energy performance preferences the driver offers, empty unless the driver implements them (HWP-enabled intel_pstate, amd-pstate in active mode). |
| governor | [string](#string) |  | Governor is the scaling governor currently in effect. |
| energy_performance_preference | [string](#string) |  | EnergyPerformancePreference is the energy performance preference currently in effect. |
| cpu_info_min_frequency_khz | [uint64](#uint64) |  | CPUInfoMinFrequencyKhz is the lowest frequency the hardware supports, in kHz. |
| cpu_info_max_frequency_khz | [uint64](#uint64) |  | CPUInfoMaxFrequencyKhz is the highest frequency the hardware supports, in kHz. |
| base_frequency_khz | [uint64](#uint64) |  | BaseFrequencyKhz is the sustained (non-turbo) frequency, in kHz, reported only by some drivers. |
| cpu_capacity | [uint32](#uint32) |  | CPUCapacity is the scheduler's capacity rating of the policy's first CPU, relative to 1024 for the most capable CPU in the system. On asymmetric systems it distinguishes big from little cores. |
| core_type | [string](#string) |  | CoreType is `performance` or `efficiency` on CPUs with a hybrid topology, empty otherwise. |
| scaling_min_frequency_khz | [uint64](#uint64) |  | ScalingMinFrequencyKhz is the lowest frequency the policy currently allows the governor to pick, in kHz. |
| scaling_max_frequency_khz | [uint64](#uint64) |  | ScalingMaxFrequencyKhz is the highest frequency the policy currently allows the governor to pick, in kHz. |






<a name="talos.resource.definitions.hardware.MemoryModuleSpec"></a>

### MemoryModuleSpec
MemoryModuleSpec represents a single Memory.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint32](#uint32) |  |  |
| device_locator | [string](#string) |  |  |
| bank_locator | [string](#string) |  |  |
| speed | [uint32](#uint32) |  |  |
| manufacturer | [string](#string) |  |  |
| serial_number | [string](#string) |  |  |
| asset_tag | [string](#string) |  |  |
| product_name | [string](#string) |  |  |






<a name="talos.resource.definitions.hardware.NUMANodeSpec"></a>

### NUMANodeSpec
NUMANodeSpec includes CPUless and memoryless nodes.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| cp_us | [uint32](#uint32) | repeated |  |
| memory_total_bytes | [uint64](#uint64) |  |  |






<a name="talos.resource.definitions.hardware.NUMATopologySpec"></a>

### NUMATopologySpec
NUMATopologySpec contains sorted node and logical CPU inventories.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| nodes | [NUMANodeSpec](#talos.resource.definitions.hardware.NUMANodeSpec) | repeated |  |
| present_cp_us | [uint32](#uint32) | repeated |  |
| online_cp_us | [uint32](#uint32) | repeated |  |






<a name="talos.resource.definitions.hardware.PCIDeviceSpec"></a>

### PCIDeviceSpec
PCIDeviceSpec represents a single processor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| class | [string](#string) |  |  |
| subclass | [string](#string) |  |  |
| vendor | [string](#string) |  |  |
| product | [string](#string) |  |  |
| class_id | [string](#string) |  |  |
| subclass_id | [string](#string) |  |  |
| vendor_id | [string](#string) |  |  |
| product_id | [string](#string) |  |  |
| driver | [string](#string) |  |  |






<a name="talos.resource.definitions.hardware.PCIDriverRebindConfigSpec"></a>

### PCIDriverRebindConfigSpec
PCIDriverRebindConfigSpec describes PCI rebind configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pciid | [string](#string) |  |  |
| target_driver | [string](#string) |  |  |






<a name="talos.resource.definitions.hardware.PCIDriverRebindStatusSpec"></a>

### PCIDriverRebindStatusSpec
PCIDriverRebindStatusSpec describes status of rebinded drivers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pciid | [string](#string) |  |  |
| target_driver | [string](#string) |  |  |
| phase | [talos.resource.definitions.enums.HardwarePCIDriverRebindPhase](#talos.resource.definitions.enums.HardwarePCIDriverRebindPhase) |  |  |






<a name="talos.resource.definitions.hardware.ProcessorSpec"></a>

### ProcessorSpec
ProcessorSpec represents a single processor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| socket | [string](#string) |  |  |
| manufacturer | [string](#string) |  |  |
| product_name | [string](#string) |  |  |
| max_speed | [uint32](#uint32) |  | MaxSpeed is in megahertz (MHz). |
| boot_speed | [uint32](#uint32) |  | BootSpeed is in megahertz (MHz). |
| status | [uint32](#uint32) |  |  |
| serial_number | [string](#string) |  |  |
| asset_tag | [string](#string) |  |  |
| part_number | [string](#string) |  |  |
| core_count | [uint32](#uint32) |  |  |
| core_enabled | [uint32](#uint32) |  |  |
| thread_count | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.hardware.SystemInformationSpec"></a>

### SystemInformationSpec
SystemInformationSpec represents the system information obtained from smbios.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| manufacturer | [string](#string) |  |  |
| product_name | [string](#string) |  |  |
| version | [string](#string) |  |  |
| serial_number | [string](#string) |  |  |
| uuid | [string](#string) |  |  |
| wake_up_type | [string](#string) |  |  |
| sku_number | [string](#string) |  |  |
| bios_version | [string](#string) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/hypervisor/hypervisor.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/hypervisor/hypervisor.proto



<a name="talos.resource.definitions.hypervisor.CloudInitSpecSpec"></a>

### CloudInitSpecSpec
CloudInitSpecSpec carries opaque payload bytes (strings preserve verbatim content).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool | [string](#string) |  |  |
| meta_data | [string](#string) |  |  |
| user_data | [string](#string) |  |  |
| network_config | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.CloudInitStatusSpec"></a>

### CloudInitStatusSpec
CloudInitStatusSpec never contains the raw guest seed.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| virtual_machine | [string](#string) |  |  |
| pool | [string](#string) |  |  |
| name | [string](#string) |  |  |
| path | [string](#string) |  | Path and VolumeID pin the backing identity and prevent stale readiness across remounts. |
| volume_id | [string](#string) |  |  |
| digest | [string](#string) |  |  |
| size_bytes | [uint64](#uint64) |  |  |
| input_digest | [string](#string) |  |  |
| observed_generation | [string](#string) |  |  |
| phase | [talos.resource.definitions.enums.HypervisorCloudInitPhase](#talos.resource.definitions.enums.HypervisorCloudInitPhase) |  |  |
| error | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.ContentLibraryStatusSpec"></a>

### ContentLibraryStatusSpec
ContentLibraryStatusSpec is the spec for ContentLibraryStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  | VolumeID is the block volume ID of the volume backing the library, e.g. "u-vm-images".<br><br>Deprecated: use VolumeName. Still populated for compatibility with older clients and nodes. |
| path | [string](#string) |  | Path is the absolute path of the library's contents, the target the backing volume is mounted at.<br><br>Only meaningful when Ready. |
| phase | [talos.resource.definitions.enums.HypervisorContentLibraryPhase](#talos.resource.definitions.enums.HypervisorContentLibraryPhase) |  | Phase is Ready once the backing volume is mounted. |
| error | [string](#string) |  | Error describes why the library is not ready. |
| fingerprint | [string](#string) |  | Fingerprint changes whenever the files in the library do (name, size, modification time). |
| volume_name | [string](#string) |  | VolumeName is the name of the user, existing or external volume backing the library, e.g. "vm-images". |






<a name="talos.resource.definitions.hypervisor.VirtualMachineAgentSpec"></a>

### VirtualMachineAgentSpec
VirtualMachineAgentSpec describes the qemu-guest-agent channel attached to the guest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  | Enabled attaches the org.qemu.guest_agent.0 virtio-serial channel to the domain. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineCPUPlacementSpec"></a>

### VirtualMachineCPUPlacementSpec
VirtualMachineCPUPlacementSpec is the spec for VirtualMachineCPUPlacement.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| partition | [string](#string) |  |  |
| slice | [string](#string) |  |  |
| exclusive | [bool](#bool) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineCPUSpec"></a>

### VirtualMachineCPUSpec
VirtualMachineCPUSpec describes the desired virtual CPUs and the host CPU time they may consume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| count | [uint32](#uint32) |  |  |
| limit | [uint64](#uint64) |  | Limit is the whole-domain host CPU ceiling in millicores; zero means unlimited. |
| pins | [VirtualMachineVCPUPinSpec](#talos.resource.definitions.hypervisor.VirtualMachineVCPUPinSpec) | repeated | Pins are the per-vCPU host CPU pins; an unlisted vCPU is unpinned. |
| emulator_pin | [string](#string) |  | EmulatorPin is the host CPU list the emulator threads are pinned to; empty means unpinned. |
| topology | [VirtualMachineCPUTopologySpec](#talos.resource.definitions.hypervisor.VirtualMachineCPUTopologySpec) |  | Topology is the guest-visible CPU geometry; nil leaves it to libvirt. |
| slice | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineCPUTopologySpec"></a>

### VirtualMachineCPUTopologySpec
VirtualMachineCPUTopologySpec describes the sockets, cores and threads presented to the guest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sockets | [uint32](#uint32) |  |  |
| cores | [uint32](#uint32) |  |  |
| threads | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineCloudInitSpec"></a>

### VirtualMachineCloudInitSpec
VirtualMachineCloudInitSpec is backend-neutral guest seed intent.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool | [string](#string) |  |  |
| meta_data | [string](#string) |  |  |
| user_data | [string](#string) |  |  |
| network_config | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineConsoleSpec"></a>

### VirtualMachineConsoleSpec
VirtualMachineConsoleSpec describes requested guest consoles.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| serial | [bool](#bool) |  |  |
| vnc | [bool](#bool) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDiskFromImageSpec"></a>

### VirtualMachineDiskFromImageSpec
VirtualMachineDiskFromImageSpec identifies an image in a content library.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| library | [string](#string) |  |  |
| file | [string](#string) |  |  |
| digest | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDiskProvisionSpec"></a>

### VirtualMachineDiskProvisionSpec
VirtualMachineDiskProvisionSpec names exactly one volume-content source.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| blank | [bool](#bool) |  |  |
| from_image | [VirtualMachineDiskFromImageSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskFromImageSpec) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDiskSpec"></a>

### VirtualMachineDiskSpec
VirtualMachineDiskSpec describes a disk before its volume has a host source.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| pool | [string](#string) |  |  |
| size | [uint64](#uint64) |  |  |
| format | [string](#string) |  |  |
| bus | [string](#string) |  |  |
| type | [string](#string) |  |  |
| boot_order | [uint32](#uint32) |  |  |
| provision | [VirtualMachineDiskProvisionSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskProvisionSpec) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDiskStatusSpec"></a>

### VirtualMachineDiskStatusSpec
VirtualMachineDiskStatusSpec is the spec for VirtualMachineDiskStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| virtual_machine | [string](#string) |  | VirtualMachine is the name of the virtual machine the disk belongs to. |
| name | [string](#string) |  | Name is the disk's name within that virtual machine. |
| source_path | [string](#string) |  | SourcePath is the absolute host path libvirt opens.<br><br>Only meaningful when Ready. |
| format | [string](#string) |  | Format is the on-host format of SourcePath, as libvirt's disk driver type.<br><br>Only meaningful when Ready. |
| read_only | [bool](#bool) |  | ReadOnly is true when the guest must not write to the source. |
| phase | [talos.resource.definitions.enums.HypervisorVirtualMachineDiskPhase](#talos.resource.definitions.enums.HypervisorVirtualMachineDiskPhase) |  | Phase reports whether the source may be attached or observation is unavailable. |
| error | [string](#string) |  | Error describes why the disk is not ready. |
| image | [VirtualMachineDiskFromImageSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskFromImageSpec) |  | Image is the content library image this status resolved. |
| pool | [string](#string) |  | Pool is the storage pool the disk's volume lives in, for a disk provisioned into one.<br><br>Stamped whether or not the disk resolved, so a failed one still names what it was for. That is what lets a pool a running guest is reading from be recognized as in use: a status which did not resolve has no SourcePath to go on. |
| volume | [string](#string) |  | Volume is the name of that volume within the pool.<br><br>Stamped whether or not the disk resolved, for the same reason as Pool. |
| size | [uint64](#uint64) |  | Size is the volume's actual logical capacity in bytes.<br><br>It may exceed the size configured: a volume is never shrunk. |
| blank | [bool](#bool) |  | Blank is true when the disk was provisioned as an empty volume. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDomainSpecSpec"></a>

### VirtualMachineDomainSpecSpec
VirtualMachineDomainSpecSpec is the spec for VirtualMachineDomainSpec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| domain_xml | [string](#string) |  | DomainXML is the libvirt domain description used to start the guest. |
| power_state | [string](#string) |  | PowerState selects running or stopped transient-domain behavior. |
| disks | [string](#string) | repeated | Disks lists the IDs of the VirtualMachineDiskStatus resources DomainXML attaches.<br><br>It is what the controller which starts the domain holds against, rather than the virtual machine's configuration, which moves ahead of the definition libvirt is running. |
| cloud_init | [string](#string) |  | CloudInit identifies the seed status this domain has attached and must hold. |
| observed_generation | [string](#string) |  | ObservedGeneration identifies the producer spec and power override used to render this definition. |
| stop_mode | [string](#string) |  | StopMode selects whether a stop asks the guest to power off or destroys the domain.<br><br>Carried alongside PowerState rather than read off the virtual machine's configuration, so that the way a domain is taken down is the one which was declared for the definition that is running, and so that the controller which withdraws an unrenderable definition can demand a stop the guest cannot refuse. |
| stop_request | [string](#string) |  | StopRequest identifies the immutable stop whose shutdown delivery is being tracked. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineDomainStatusSpec"></a>

### VirtualMachineDomainStatusSpec
VirtualMachineDomainStatusSpec describes a domain as observed in libvirt.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |
| power_state | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState) |  |  |
| error | [string](#string) |  |  |
| state | [uint32](#uint32) |  |  |
| max_memory_ki_b | [uint64](#uint64) |  |  |
| memory_ki_b | [uint64](#uint64) |  |  |
| vcp_us | [uint32](#uint32) |  |  |
| interfaces | [VirtualMachineGuestInterfaceSpec](#talos.resource.definitions.hypervisor.VirtualMachineGuestInterfaceSpec) | repeated |  |
| definition | [string](#string) |  | Definition is the digest of the definition Talos started the domain from, empty when unowned. |
| cpu_limit | [uint64](#uint64) |  | CPULimit is the CPU limit in millicores of the running definition, zero without one. |
| partition | [string](#string) |  | Partition is the resource partition of the running definition. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineFirmwareSpec"></a>

### VirtualMachineFirmwareSpec
VirtualMachineFirmwareSpec describes firmware selection without host firmware paths.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [string](#string) |  |  |
| secure_boot | [bool](#bool) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineGuestInterfaceSpec"></a>

### VirtualMachineGuestInterfaceSpec
VirtualMachineGuestInterfaceSpec is one guest interface reported by the qemu-guest-agent.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| hardware_addr | [string](#string) |  |  |
| ip_addresses | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineGuestSpec"></a>

### VirtualMachineGuestSpec
VirtualMachineGuestSpec describes guest-side features that need host-side plumbing.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| agent | [VirtualMachineAgentSpec](#talos.resource.definitions.hypervisor.VirtualMachineAgentSpec) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineInterfaceSpec"></a>

### VirtualMachineInterfaceSpec
VirtualMachineInterfaceSpec describes a network interface attached to a host link.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name of the virtual machine interface config (not reflected in the guest) |
| link | [string](#string) |  | Link identifier, as seen from the host |
| hardware_addr | [string](#string) |  | HardwareAddr is the address presented to the guest.<br><br>Empty when it is to be derived from the virtual machine and interface names. |
| trust_guest_rx_filters | [bool](#bool) |  | TrustGuestRxFilters applies the guest's receive filter updates to the host-side macvtap device, so IPv6 multicast (NDP, DHCPv6) can reach the guest. The guest can then also set the device's MAC to any address and turn on promiscuous or all-multicast mode, which propagates to the host link. |
| attachment | [string](#string) |  | Attachment is how the interface is attached to the host link: macvtap or bridge. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineLifecycleSpec"></a>

### VirtualMachineLifecycleSpec
VirtualMachineLifecycleSpec is the spec for VirtualMachineLifecycle.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| shutdown_deadline | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | ShutdownDeadline is set when the resource is torn down: all virtual machines have to be stopped by then. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineMemoryBallooningSpec"></a>

### VirtualMachineMemoryBallooningSpec
VirtualMachineMemoryBallooningSpec describes the desired memory ballooning state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineMemoryNUMASpec"></a>

### VirtualMachineMemoryNUMASpec
VirtualMachineMemoryNUMASpec places the guest memory on host NUMA nodes.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [string](#string) |  |  |
| nodes | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineMemorySpec"></a>

### VirtualMachineMemorySpec
VirtualMachineMemorySpec describes the desired guest memory.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint64](#uint64) |  | Size is the guest memory size in bytes. |
| ballooning | [VirtualMachineMemoryBallooningSpec](#talos.resource.definitions.hypervisor.VirtualMachineMemoryBallooningSpec) |  |  |
| numa | [VirtualMachineMemoryNUMASpec](#talos.resource.definitions.hypervisor.VirtualMachineMemoryNUMASpec) |  | NUMA is the host NUMA placement of the guest memory; nil leaves placement to the host. |






<a name="talos.resource.definitions.hypervisor.VirtualMachinePowerOverrideSpec"></a>

### VirtualMachinePowerOverrideSpec
VirtualMachinePowerOverrideSpec describes the power state a virtual machine is driven towards.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| power_state | [string](#string) |  | PowerState overrides the configured power state. |
| stop_request | [string](#string) |  | StopRequest is the stop asked for, encoded as "<mode>/<id>"; empty unless stopped. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineProfileCPUFeatureSpec"></a>

### VirtualMachineProfileCPUFeatureSpec
VirtualMachineProfileCPUFeatureSpec defines a guest CPU feature policy.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| policy | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUFeaturePolicy) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineProfileCPUSpec"></a>

### VirtualMachineProfileCPUSpec
VirtualMachineProfileCPUSpec defines a guest-visible CPU model.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUMode](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileCPUMode) |  |  |
| model | [string](#string) |  |  |
| fallback | [string](#string) |  |  |
| features | [VirtualMachineProfileCPUFeatureSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileCPUFeatureSpec) | repeated |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineProfileSpecSpec"></a>

### VirtualMachineProfileSpecSpec
VirtualMachineProfileSpecSpec is the spec for VirtualMachineProfileSpec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| builtin | [bool](#bool) |  |  |
| machine | [string](#string) |  |  |
| cpu | [VirtualMachineProfileCPUSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileCPUSpec) |  |  |
| timers | [VirtualMachineProfileTimersSpec](#talos.resource.definitions.hypervisor.VirtualMachineProfileTimersSpec) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineProfileTimersSpec"></a>

### VirtualMachineProfileTimersSpec
VirtualMachineProfileTimersSpec defines the guest-visible platform timers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hpet | [bool](#bool) |  |  |
| rtc_tick_policy | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileRTCTickPolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfileRTCTickPolicy) |  |  |
| pit_tick_policy | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfilePITTickPolicy](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineProfilePITTickPolicy) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineSpecSpec"></a>

### VirtualMachineSpecSpec
VirtualMachineSpecSpec is the spec for VirtualMachineSpec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cpu | [VirtualMachineCPUSpec](#talos.resource.definitions.hypervisor.VirtualMachineCPUSpec) |  |  |
| memory | [VirtualMachineMemorySpec](#talos.resource.definitions.hypervisor.VirtualMachineMemorySpec) |  |  |
| power_state | [string](#string) |  | PowerState is the producer's intent, before temporary power overrides. |
| firmware | [VirtualMachineFirmwareSpec](#talos.resource.definitions.hypervisor.VirtualMachineFirmwareSpec) |  |  |
| console | [VirtualMachineConsoleSpec](#talos.resource.definitions.hypervisor.VirtualMachineConsoleSpec) |  |  |
| disks | [VirtualMachineDiskSpec](#talos.resource.definitions.hypervisor.VirtualMachineDiskSpec) | repeated |  |
| interfaces | [VirtualMachineInterfaceSpec](#talos.resource.definitions.hypervisor.VirtualMachineInterfaceSpec) | repeated |  |
| cloud_init | [VirtualMachineCloudInitSpec](#talos.resource.definitions.hypervisor.VirtualMachineCloudInitSpec) |  |  |
| guest | [VirtualMachineGuestSpec](#talos.resource.definitions.hypervisor.VirtualMachineGuestSpec) |  |  |
| video | [VirtualMachineVideoSpec](#talos.resource.definitions.hypervisor.VirtualMachineVideoSpec) |  | Video is the graphics device presented to the guest. |
| profile | [string](#string) |  | Profile names the guest hardware profile; empty selects the builtin host profile. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineStatusSpec"></a>

### VirtualMachineStatusSpec
VirtualMachineStatusSpec describes observed power state and reconciliation stage.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| power_state | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachinePowerState) |  | PowerState is the matched domain's observed power, or unknown when no domain was observed. |
| stage | [talos.resource.definitions.enums.HypervisorhelpersVirtualMachineStage](#talos.resource.definitions.enums.HypervisorhelpersVirtualMachineStage) |  | Stage distinguishes unknown observation, convergence, readiness, and observed obstacles. |
| error | [string](#string) |  | Error describes an observation failure or obstacle, when known. |
| addresses | [string](#string) | repeated | Addresses is the flat list of guest IP addresses in CIDR form, as reported by qemu-guest-agent. |
| interfaces | [VirtualMachineGuestInterfaceSpec](#talos.resource.definitions.hypervisor.VirtualMachineGuestInterfaceSpec) | repeated | Interfaces is the per-interface view returned by qemu-guest-agent. |
| observed_generation | [string](#string) |  | ObservedGeneration identifies the effective intent and exact domain incarnation and version this status was composed from. |
| state_since | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | StateSince is when PowerState or Stage last changed: how long the VM has been in its current state. |
| restart_pending | [bool](#bool) |  | RestartPending reports that the running domain was started from an older definition, which differs only in its hardware profile: the change applies at the next cold boot. |






<a name="talos.resource.definitions.hypervisor.VirtualMachineVCPUPinSpec"></a>

### VirtualMachineVCPUPinSpec
VirtualMachineVCPUPinSpec pins one guest vCPU to a host CPU list.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| vcpu | [uint32](#uint32) |  |  |
| cp_us | [string](#string) |  |  |






<a name="talos.resource.definitions.hypervisor.VirtualMachineVideoSpec"></a>

### VirtualMachineVideoSpec
VirtualMachineVideoSpec describes the virtual graphics device.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| model | [string](#string) |  |  |
| vram_mi_b | [uint32](#uint32) |  |  |
| enabled | [bool](#bool) |  | Enabled is resolved from the configuration: a VNC console always enables it. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/proto/proto.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/proto/proto.proto



<a name="talos.resource.definitions.proto.LinuxIDMapping"></a>

### LinuxIDMapping
LinuxIDMapping specifies UID/GID mappings.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| container_id | [uint32](#uint32) |  |  |
| host_id | [uint32](#uint32) |  |  |
| size | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.proto.Mount"></a>

### Mount
Mount specifies a mount for a container.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| destination | [string](#string) |  |  |
| type | [string](#string) |  |  |
| source | [string](#string) |  |  |
| options | [string](#string) | repeated |  |
| uid_mappings | [LinuxIDMapping](#talos.resource.definitions.proto.LinuxIDMapping) | repeated |  |
| gid_mappings | [LinuxIDMapping](#talos.resource.definitions.proto.LinuxIDMapping) | repeated |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/k8s/k8s.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/k8s/k8s.proto



<a name="talos.resource.definitions.k8s.APIServerConfigSpec"></a>

### APIServerConfigSpec
APIServerConfigSpec is configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| cloud_provider | [string](#string) |  |  |
| control_plane_endpoint | [string](#string) |  |  |
| etcd_servers | [string](#string) | repeated |  |
| local_port | [int64](#int64) |  |  |
| service_cid_rs | [string](#string) | repeated |  |
| extra_volumes | [ExtraVolume](#talos.resource.definitions.k8s.ExtraVolume) | repeated |  |
| environment_variables | [APIServerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.APIServerConfigSpec.EnvironmentVariablesEntry) | repeated |  |
| advertised_address | [string](#string) |  |  |
| resources | [Resources](#talos.resource.definitions.k8s.Resources) |  |  |
| extra_args | [APIServerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.APIServerConfigSpec.ExtraArgsEntry) | repeated |  |
| startup_probes_enabled | [bool](#bool) |  |  |
| use_authentication_config | [bool](#bool) |  |  |
| args | [string](#string) | repeated |  |
| se_linux_level | [string](#string) |  | SELinuxLevel is the fixed MCS level of the kube-apiserver pod, empty when pods run without categories. |






<a name="talos.resource.definitions.k8s.APIServerConfigSpec.EnvironmentVariablesEntry"></a>

### APIServerConfigSpec.EnvironmentVariablesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.APIServerConfigSpec.ExtraArgsEntry"></a>

### APIServerConfigSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.k8s.ArgValues) |  |  |






<a name="talos.resource.definitions.k8s.APIServerStatusSpec"></a>

### APIServerStatusSpec
APIServerStatusSpec describes the status of the local kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | Ready is the pod Ready condition, it reflects the kube-apiserver health only if the readiness probe is enabled. |






<a name="talos.resource.definitions.k8s.AdmissionControlConfigSpec"></a>

### AdmissionControlConfigSpec
AdmissionControlConfigSpec is configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| config | [AdmissionPluginSpec](#talos.resource.definitions.k8s.AdmissionPluginSpec) | repeated |  |






<a name="talos.resource.definitions.k8s.AdmissionPluginSpec"></a>

### AdmissionPluginSpec
AdmissionPluginSpec is a single admission plugin configuration Admission Control plugins.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| configuration | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |






<a name="talos.resource.definitions.k8s.ArgValues"></a>

### ArgValues
ArgValues represents values for a command line argument which can be specified multiple times.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| values | [string](#string) | repeated |  |






<a name="talos.resource.definitions.k8s.AuditPolicyConfigSpec"></a>

### AuditPolicyConfigSpec
AuditPolicyConfigSpec is audit policy configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |






<a name="talos.resource.definitions.k8s.AuthenticationConfigSpec"></a>

### AuthenticationConfigSpec
AuthenticationConfigSpec is authentication configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| token_webhook | [AuthenticationTokenWebhookSpec](#talos.resource.definitions.k8s.AuthenticationTokenWebhookSpec) |  |  |






<a name="talos.resource.definitions.k8s.AuthenticationTokenWebhookSpec"></a>

### AuthenticationTokenWebhookSpec
AuthenticationTokenWebhookSpec is webhook token authentication configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| kubeconfig | [string](#string) |  |  |
| version | [string](#string) |  |  |
| cache_ttl | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |






<a name="talos.resource.definitions.k8s.AuthorizationAuthorizersSpec"></a>

### AuthorizationAuthorizersSpec
AuthorizationAuthorizersSpec is a configuration of authorization authorizers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [string](#string) |  |  |
| name | [string](#string) |  |  |
| webhook | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| kubeconfig | [string](#string) |  | Kubeconfig is rendered into the kube-apiserver static pod and set as the webhook connection info. |






<a name="talos.resource.definitions.k8s.AuthorizationConfigSpec"></a>

### AuthorizationConfigSpec
AuthorizationConfigSpec is authorization configuration for kube-apiserver.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| config | [AuthorizationAuthorizersSpec](#talos.resource.definitions.k8s.AuthorizationAuthorizersSpec) | repeated |  |






<a name="talos.resource.definitions.k8s.BootstrapManifestsConfigSpec"></a>

### BootstrapManifestsConfigSpec
BootstrapManifestsConfigSpec is configuration for bootstrap manifests.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| server | [string](#string) |  |  |
| cluster_domain | [string](#string) |  |  |
| pod_cid_rs | [string](#string) | repeated |  |
| proxy_enabled | [bool](#bool) |  |  |
| proxy_image | [string](#string) |  |  |
| proxy_args | [string](#string) | repeated |  |
| core_dns_enabled | [bool](#bool) |  |  |
| core_dns_image | [string](#string) |  |  |
| dns_service_ip | [string](#string) |  |  |
| dns_service_i_pv6 | [string](#string) |  |  |
| flannel_enabled | [bool](#bool) |  |  |
| flannel_image | [string](#string) |  |  |
| pod_security_policy_enabled | [bool](#bool) |  |  |
| talos_api_service_enabled | [bool](#bool) |  |  |
| flannel_extra_args | [string](#string) | repeated |  |
| flannel_kube_service_host | [string](#string) |  |  |
| flannel_kube_service_port | [string](#string) |  |  |
| flannel_kube_network_policies_enabled | [bool](#bool) |  |  |
| flannel_kube_network_policies_image | [string](#string) |  |  |
| cni_name | [string](#string) |  |  |
| flannel_backend_mtu | [uint32](#uint32) |  |  |
| flannel_backend_type | [string](#string) |  |  |
| flannel_backend_port | [uint32](#uint32) |  |  |
| flannel_resources | [Resources](#talos.resource.definitions.k8s.Resources) |  |  |
| flannel_backend_extra_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| proxy_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| proxy_resources | [Resources](#talos.resource.definitions.k8s.Resources) |  |  |
| proxy_config_checksum | [string](#string) |  |  |
| flannel_kube_network_policies_args | [string](#string) | repeated |  |
| flannel_healthz_port | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.k8s.ConfigStatusSpec"></a>

### ConfigStatusSpec
ConfigStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| version | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.ControllerManagerConfigSpec"></a>

### ControllerManagerConfigSpec
ControllerManagerConfigSpec is configuration for kube-controller-manager.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| image | [string](#string) |  |  |
| cloud_provider | [string](#string) |  |  |
| pod_cid_rs | [string](#string) | repeated |  |
| service_cid_rs | [string](#string) | repeated |  |
| extra_volumes | [ExtraVolume](#talos.resource.definitions.k8s.ExtraVolume) | repeated |  |
| environment_variables | [ControllerManagerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.ControllerManagerConfigSpec.EnvironmentVariablesEntry) | repeated |  |
| resources | [Resources](#talos.resource.definitions.k8s.Resources) |  |  |
| extra_args | [ControllerManagerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.ControllerManagerConfigSpec.ExtraArgsEntry) | repeated |  |
| args | [string](#string) | repeated |  |
| node_cidr_mask_size_i_pv4 | [int64](#int64) |  |  |
| node_cidr_mask_size_i_pv6 | [int64](#int64) |  |  |






<a name="talos.resource.definitions.k8s.ControllerManagerConfigSpec.EnvironmentVariablesEntry"></a>

### ControllerManagerConfigSpec.EnvironmentVariablesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.ControllerManagerConfigSpec.ExtraArgsEntry"></a>

### ControllerManagerConfigSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.k8s.ArgValues) |  |  |






<a name="talos.resource.definitions.k8s.EndpointSpec"></a>

### EndpointSpec
EndpointSpec describes a list of endpoints to connect to.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addresses | [common.NetIP](#common.NetIP) | repeated |  |
| hosts | [string](#string) | repeated |  |






<a name="talos.resource.definitions.k8s.EtcdEncryptionConfigSpec"></a>

### EtcdEncryptionConfigSpec
EtcdEncryptionConfigSpec describes root Kubernetes secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| configuration | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.ExtraManifest"></a>

### ExtraManifest
ExtraManifest defines a single extra manifest to download.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| url | [string](#string) |  |  |
| priority | [string](#string) |  |  |
| extra_headers | [ExtraManifest.ExtraHeadersEntry](#talos.resource.definitions.k8s.ExtraManifest.ExtraHeadersEntry) | repeated |  |
| inline_manifest | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.ExtraManifest.ExtraHeadersEntry"></a>

### ExtraManifest.ExtraHeadersEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.ExtraManifestsConfigSpec"></a>

### ExtraManifestsConfigSpec
ExtraManifestsConfigSpec is configuration for extra bootstrap manifests.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| extra_manifests | [ExtraManifest](#talos.resource.definitions.k8s.ExtraManifest) | repeated |  |






<a name="talos.resource.definitions.k8s.ExtraVolume"></a>

### ExtraVolume
ExtraVolume is a configuration of extra volume.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| host_path | [string](#string) |  |  |
| mount_path | [string](#string) |  |  |
| read_only | [bool](#bool) |  |  |






<a name="talos.resource.definitions.k8s.KubePrismConfigSpec"></a>

### KubePrismConfigSpec
KubePrismConfigSpec describes KubePrismConfig data.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host | [string](#string) |  |  |
| port | [int64](#int64) |  |  |
| endpoints | [KubePrismEndpoint](#talos.resource.definitions.k8s.KubePrismEndpoint) | repeated |  |
| readiness_check | [bool](#bool) |  | ReadinessCheck enables upstream health checks via the API server readiness endpoint. |
| tls_server_name | [string](#string) |  | TLSServerName is the server name used to verify the API server certificate (readiness check only). |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated | AcceptedCAs are the CAs used to verify the API server certificate (readiness check only). |






<a name="talos.resource.definitions.k8s.KubePrismEndpoint"></a>

### KubePrismEndpoint
KubePrismEndpoint holds data for control plane endpoint.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host | [string](#string) |  |  |
| port | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.k8s.KubePrismEndpointsSpec"></a>

### KubePrismEndpointsSpec
KubePrismEndpointsSpec describes KubePrismEndpoints configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoints | [KubePrismEndpoint](#talos.resource.definitions.k8s.KubePrismEndpoint) | repeated |  |






<a name="talos.resource.definitions.k8s.KubePrismStatusesSpec"></a>

### KubePrismStatusesSpec
KubePrismStatusesSpec describes KubePrismStatuses data.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host | [string](#string) |  |  |
| healthy | [bool](#bool) |  |  |






<a name="talos.resource.definitions.k8s.KubeletConfigSpec"></a>

### KubeletConfigSpec
KubeletConfigSpec holds the source of kubelet configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| cluster_dns | [string](#string) | repeated |  |
| cluster_domain | [string](#string) |  |  |
| extra_mounts | [talos.resource.definitions.proto.Mount](#talos.resource.definitions.proto.Mount) | repeated |  |
| extra_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| cloud_provider_external | [bool](#bool) |  |  |
| default_runtime_seccomp_enabled | [bool](#bool) |  |  |
| skip_node_registration | [bool](#bool) |  |  |
| static_pod_list_url | [string](#string) |  |  |
| disable_manifests_directory | [bool](#bool) |  |  |
| enable_fs_quota_monitoring | [bool](#bool) |  |  |
| credential_provider_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| extra_args | [KubeletConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.ExtraArgsEntry) | repeated |  |
| register_with_taints | [KubeletConfigSpec.RegisterWithTaintsEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.RegisterWithTaintsEntry) | repeated |  |
| kubepods_memory_limit | [uint64](#uint64) |  | KubepodsMemoryLimit is the WorkloadResourceConfig kubepods limit as an absolute size in bytes. |
| credential_provider_files | [KubeletConfigSpec.CredentialProviderFilesEntry](#talos.resource.definitions.k8s.KubeletConfigSpec.CredentialProviderFilesEntry) | repeated | CredentialProviderFiles maps file names to the contents of the credential provider plugin configuration files. |
| memory_reserved | [uint64](#uint64) |  | MemoryReserved is WorkloadResourceConfig reserved.memory, or the default for the machine type, in bytes. |
| kubepods_memory_percent | [uint64](#uint64) |  | KubepodsMemoryPercent is the WorkloadResourceConfig kubepods limit in percent of the memory beyond MemoryReserved. |






<a name="talos.resource.definitions.k8s.KubeletConfigSpec.CredentialProviderFilesEntry"></a>

### KubeletConfigSpec.CredentialProviderFilesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.KubeletConfigSpec.ExtraArgsEntry"></a>

### KubeletConfigSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.k8s.ArgValues) |  |  |






<a name="talos.resource.definitions.k8s.KubeletConfigSpec.RegisterWithTaintsEntry"></a>

### KubeletConfigSpec.RegisterWithTaintsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.KubeletKubeconfigSpec"></a>

### KubeletKubeconfigSpec
KubeletKubeconfigSpec describes the current kubelet client credentials.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hash | [string](#string) |  | Hash is a content digest of the kubeconfig file and of the certificates it references on disk (kubelet rotates its client certificate without ever touching the kubeconfig). It changes whenever the credentials change, which is the signal consumers use to rebuild their Kubernetes clients. |






<a name="talos.resource.definitions.k8s.KubeletSpecSpec"></a>

### KubeletSpecSpec
KubeletSpecSpec holds the source of kubelet configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| args | [string](#string) | repeated |  |
| extra_mounts | [talos.resource.definitions.proto.Mount](#talos.resource.definitions.proto.Mount) | repeated |  |
| expected_nodename | [string](#string) |  |  |
| config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| credential_provider_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| credential_provider_files | [KubeletSpecSpec.CredentialProviderFilesEntry](#talos.resource.definitions.k8s.KubeletSpecSpec.CredentialProviderFilesEntry) | repeated | CredentialProviderFiles maps file names to the contents of the credential provider plugin configuration files. |






<a name="talos.resource.definitions.k8s.KubeletSpecSpec.CredentialProviderFilesEntry"></a>

### KubeletSpecSpec.CredentialProviderFilesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.KubeletStatusSpec"></a>

### KubeletStatusSpec
KubeletStatusSpec describes the current kubelet state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  | Image is the kubelet image reference. |






<a name="talos.resource.definitions.k8s.ManifestSpec"></a>

### ManifestSpec
ManifestSpec holds the Kubernetes resources spec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| items | [SingleManifest](#talos.resource.definitions.k8s.SingleManifest) | repeated |  |






<a name="talos.resource.definitions.k8s.ManifestStatusSpec"></a>

### ManifestStatusSpec
ManifestStatusSpec describes manifest application status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| manifests_applied | [string](#string) | repeated |  |






<a name="talos.resource.definitions.k8s.NodeAnnotationSpecSpec"></a>

### NodeAnnotationSpecSpec
NodeAnnotationSpecSpec represents an annoation that's attached to a Talos node.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.NodeIPConfigSpec"></a>

### NodeIPConfigSpec
NodeIPConfigSpec holds the Node IP specification.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| valid_subnets | [string](#string) | repeated |  |
| exclude_subnets | [string](#string) | repeated |  |






<a name="talos.resource.definitions.k8s.NodeIPSpec"></a>

### NodeIPSpec
NodeIPSpec holds the Node IP specification.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addresses | [common.NetIP](#common.NetIP) | repeated |  |






<a name="talos.resource.definitions.k8s.NodeLabelSpecSpec"></a>

### NodeLabelSpecSpec
NodeLabelSpecSpec represents a label that's attached to a Talos node.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.NodeStatusSpec"></a>

### NodeStatusSpec
NodeStatusSpec describes Kubernetes NodeStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| nodename | [string](#string) |  |  |
| node_ready | [bool](#bool) |  |  |
| unschedulable | [bool](#bool) |  |  |
| labels | [NodeStatusSpec.LabelsEntry](#talos.resource.definitions.k8s.NodeStatusSpec.LabelsEntry) | repeated |  |
| annotations | [NodeStatusSpec.AnnotationsEntry](#talos.resource.definitions.k8s.NodeStatusSpec.AnnotationsEntry) | repeated |  |
| pod_cid_rs | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |






<a name="talos.resource.definitions.k8s.NodeStatusSpec.AnnotationsEntry"></a>

### NodeStatusSpec.AnnotationsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.NodeStatusSpec.LabelsEntry"></a>

### NodeStatusSpec.LabelsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.NodeTaintSpecSpec"></a>

### NodeTaintSpecSpec
NodeTaintSpecSpec represents a label that's attached to a Talos node.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| effect | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.NodenameSpec"></a>

### NodenameSpec
NodenameSpec describes Kubernetes nodename.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| nodename | [string](#string) |  |  |
| hostname_version | [string](#string) |  |  |
| skip_node_registration | [bool](#bool) |  |  |






<a name="talos.resource.definitions.k8s.Resources"></a>

### Resources
Resources is a configuration of cpu and memory resources.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| requests | [Resources.RequestsEntry](#talos.resource.definitions.k8s.Resources.RequestsEntry) | repeated |  |
| limits | [Resources.LimitsEntry](#talos.resource.definitions.k8s.Resources.LimitsEntry) | repeated |  |






<a name="talos.resource.definitions.k8s.Resources.LimitsEntry"></a>

### Resources.LimitsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.Resources.RequestsEntry"></a>

### Resources.RequestsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.SchedulerConfigSpec"></a>

### SchedulerConfigSpec
SchedulerConfigSpec is configuration for kube-scheduler.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| image | [string](#string) |  |  |
| extra_volumes | [ExtraVolume](#talos.resource.definitions.k8s.ExtraVolume) | repeated |  |
| environment_variables | [SchedulerConfigSpec.EnvironmentVariablesEntry](#talos.resource.definitions.k8s.SchedulerConfigSpec.EnvironmentVariablesEntry) | repeated |  |
| resources | [Resources](#talos.resource.definitions.k8s.Resources) |  |  |
| config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| extra_args | [SchedulerConfigSpec.ExtraArgsEntry](#talos.resource.definitions.k8s.SchedulerConfigSpec.ExtraArgsEntry) | repeated |  |
| args | [string](#string) | repeated |  |






<a name="talos.resource.definitions.k8s.SchedulerConfigSpec.EnvironmentVariablesEntry"></a>

### SchedulerConfigSpec.EnvironmentVariablesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.SchedulerConfigSpec.ExtraArgsEntry"></a>

### SchedulerConfigSpec.ExtraArgsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [ArgValues](#talos.resource.definitions.k8s.ArgValues) |  |  |






<a name="talos.resource.definitions.k8s.SecretsStatusSpec"></a>

### SecretsStatusSpec
SecretsStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| version | [string](#string) |  |  |
| etcd_ca_fingerprint | [string](#string) |  | EtcdCAFingerprint is the fingerprint of the set of the etcd CAs (the issuing CA and the accepted CAs) the secrets were rendered with. |
| etcd_issuing_ca_fingerprint | [string](#string) |  | EtcdIssuingCAFingerprint is the fingerprint of the etcd CA which issued the rendered etcd client certificate. |






<a name="talos.resource.definitions.k8s.SingleManifest"></a>

### SingleManifest
SingleManifest is a single manifest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| object | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |






<a name="talos.resource.definitions.k8s.StaticPodServerStatusSpec"></a>

### StaticPodServerStatusSpec
StaticPodServerStatusSpec describes static pod spec, it contains marshaled *v1.Pod spec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| url | [string](#string) |  |  |






<a name="talos.resource.definitions.k8s.StaticPodSpec"></a>

### StaticPodSpec
StaticPodSpec describes static pod spec, it contains marshaled *v1.Pod spec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pod | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |






<a name="talos.resource.definitions.k8s.StaticPodStatusSpec"></a>

### StaticPodStatusSpec
StaticPodStatusSpec describes kubelet static pod status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pod_status | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/kubeaccess/kubeaccess.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/kubeaccess/kubeaccess.proto



<a name="talos.resource.definitions.kubeaccess.ConfigSpec"></a>

### ConfigSpec
ConfigSpec describes KubeSpan configuration..


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| allowed_api_roles | [string](#string) | repeated |  |
| allowed_kubernetes_namespaces | [string](#string) | repeated |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/kubespan/kubespan.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/kubespan/kubespan.proto



<a name="talos.resource.definitions.kubespan.ConfigSpec"></a>

### ConfigSpec
ConfigSpec describes KubeSpan configuration..


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| cluster_id | [string](#string) |  |  |
| shared_secret | [string](#string) |  |  |
| force_routing | [bool](#bool) |  | Force routing via KubeSpan even if the peer connection is not up. |
| advertise_kubernetes_networks | [bool](#bool) |  | Advertise Kubernetes pod networks or skip it completely. |
| mtu | [uint32](#uint32) |  | Force kubeSpan MTU size. |
| endpoint_filters | [string](#string) | repeated | If not empty, filter advertised endpoints using the list of CIDRs. |
| harvest_extra_endpoints | [bool](#bool) |  | Harvest endpoints from the peer statuses. |
| extra_endpoints | [common.NetIPPort](#common.NetIPPort) | repeated | Extra endpoints to announce. |
| exclude_advertised_networks | [common.NetIPPrefix](#common.NetIPPrefix) | repeated | If not empty, filter advertised networks using the list of CIDRs. |
| peer_endpoint_filters | [string](#string) | repeated | If not empty, filter peer endpoints to connect to using the list of CIDRs. |






<a name="talos.resource.definitions.kubespan.EndpointSpec"></a>

### EndpointSpec
EndpointSpec describes Endpoint state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| affiliate_id | [string](#string) |  |  |
| endpoint | [common.NetIPPort](#common.NetIPPort) |  |  |






<a name="talos.resource.definitions.kubespan.IdentitySpec"></a>

### IdentitySpec
IdentitySpec describes KubeSpan keys and address.

Note: IdentitySpec is persisted on disk in the STATE partition,
so YAML serialization should be kept backwards compatible.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address | [common.NetIPPrefix](#common.NetIPPrefix) |  | Address of the node on the Wireguard network. |
| subnet | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| private_key | [string](#string) |  | Public and private Wireguard keys. |
| public_key | [string](#string) |  |  |






<a name="talos.resource.definitions.kubespan.PeerSpecSpec"></a>

### PeerSpecSpec
PeerSpecSpec describes PeerSpec state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address | [common.NetIP](#common.NetIP) |  |  |
| allowed_ips | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| endpoints | [common.NetIPPort](#common.NetIPPort) | repeated |  |
| label | [string](#string) |  |  |






<a name="talos.resource.definitions.kubespan.PeerStatusSpec"></a>

### PeerStatusSpec
PeerStatusSpec describes PeerStatus state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [common.NetIPPort](#common.NetIPPort) |  | Active endpoint as seen by the Wireguard. |
| label | [string](#string) |  | Label derived from the peer spec. |
| state | [talos.resource.definitions.enums.KubespanPeerState](#talos.resource.definitions.enums.KubespanPeerState) |  | Calculated state. |
| receive_bytes | [int64](#int64) |  | Tx/Rx bytes. |
| transmit_bytes | [int64](#int64) |  |  |
| last_handshake_time | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | Handshake. |
| last_used_endpoint | [common.NetIPPort](#common.NetIPPort) |  | Endpoint selection input. |
| last_endpoint_change | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/runtime/runtime.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/runtime/runtime.proto



<a name="talos.resource.definitions.runtime.APIServiceConfigSpec"></a>

### APIServiceConfigSpec
APIServiceConfigSpec describes configuration for Talos API service (apid).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| listen_address | [string](#string) |  |  |
| node_routing_disabled | [bool](#bool) |  |  |
| readonly_role_mode | [bool](#bool) |  |  |
| skip_verifying_client_cert | [bool](#bool) |  |  |
| sidero_link_interface | [string](#string) |  | SideroLinkInterface is the name of the SideroLink interface the API is bound to.<br><br>If set, the listener accepts connections only via this interface, and in the read-only role mode the Admin role is granted to all connections: SideroLink (WireGuard) authenticates every peer on this interface. |
| sidero_link_interface_index | [uint32](#uint32) |  | SideroLinkInterfaceIndex is the index of the SideroLink interface.<br><br>The listener is bound by the index, so if the interface is re-created, the index changes and the API is restarted. |






<a name="talos.resource.definitions.runtime.BootIDSpec"></a>

### BootIDSpec
BootIDSpec presents the kernel boot ID (contents of /proc/sys/kernel/random/boot_id).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| boot_id | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.BootPartitionStatusSpec"></a>

### BootPartitionStatusSpec
BootPartitionStatusSpec describes the partition the machine was booted from.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| partition_uuid | [string](#string) |  | PartitionUUID is the GPT partition UUID of the boot partition. |






<a name="talos.resource.definitions.runtime.BootedEntrySpec"></a>

### BootedEntrySpec
BootedEntrySpec describes the booted entry resource properties.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| booted_entry | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.CPUPartitionPoolSpec"></a>

### CPUPartitionPoolSpec
CPUPartitionPoolSpec is one pool of the virtual machine root.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name is the slice name, or "shared" for the CPUs outside every named slice. |
| cp_us | [string](#string) |  |  |
| partition | [string](#string) |  | Partition is the libvirt resource partition of the pool. |






<a name="talos.resource.definitions.runtime.CPUPartitionSliceSpec"></a>

### CPUPartitionSliceSpec
CPUPartitionSliceSpec is one named subset of the virtual machine root.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| cp_us | [string](#string) |  |  |
| exclusive | [bool](#bool) |  |  |






<a name="talos.resource.definitions.runtime.CPUPartitionSpecSpec"></a>

### CPUPartitionSpecSpec
CPUPartitionSpecSpec describes the CPU partition policy of the current boot.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| roots | [CPUPartitionSpecSpec.RootsEntry](#talos.resource.definitions.runtime.CPUPartitionSpecSpec.RootsEntry) | repeated | Omitted roots are unrestricted; no roots is no policy. |
| slices | [CPUPartitionSliceSpec](#talos.resource.definitions.runtime.CPUPartitionSliceSpec) | repeated |  |






<a name="talos.resource.definitions.runtime.CPUPartitionSpecSpec.RootsEntry"></a>

### CPUPartitionSpecSpec.RootsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.CPUPartitionStatusSpec"></a>

### CPUPartitionStatusSpec
CPUPartitionStatusSpec describes the applied CPU partition policy.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| kubelet_reserved_cp_us | [string](#string) |  | KubeletReservedCPUs is set when kubepods is bounded: the online CPUs outside kubepods. |
| virtual_machine_pools | [CPUPartitionPoolSpec](#talos.resource.definitions.runtime.CPUPartitionPoolSpec) | repeated | VirtualMachinePools is set when the virtual machine root is bounded. |
| error | [string](#string) |  | Error is why the policy failed to apply. |






<a name="talos.resource.definitions.runtime.DevicesStatusSpec"></a>

### DevicesStatusSpec
DevicesStatusSpec is the spec for devices status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | Devices are settled down and ready to be used. |






<a name="talos.resource.definitions.runtime.DiagnosticSpec"></a>

### DiagnosticSpec
DiagnosticSpec is the spec for devices status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| message | [string](#string) |  | Short message describing the problem. |
| details | [string](#string) | repeated | Details about the problem. |






<a name="talos.resource.definitions.runtime.EnvironmentSpec"></a>

### EnvironmentSpec
EnvironmentSpec describes the specification of Environment resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| variables | [string](#string) | repeated |  |






<a name="talos.resource.definitions.runtime.EventSinkConfigSpec"></a>

### EventSinkConfigSpec
EventSinkConfigSpec describes configuration of Talos event log streaming.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.ExtensionServiceConfigFile"></a>

### ExtensionServiceConfigFile
ExtensionServiceConfigFile describes extensions service config files.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| content | [string](#string) |  |  |
| mount_path | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.ExtensionServiceConfigSpec"></a>

### ExtensionServiceConfigSpec
ExtensionServiceConfigSpec describes status of rendered extensions service config files.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| files | [ExtensionServiceConfigFile](#talos.resource.definitions.runtime.ExtensionServiceConfigFile) | repeated |  |
| environment | [string](#string) | repeated |  |






<a name="talos.resource.definitions.runtime.ExtensionServiceConfigStatusSpec"></a>

### ExtensionServiceConfigStatusSpec
ExtensionServiceConfigStatusSpec describes status of rendered extensions service config files.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| spec_version | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.ImageFactorySchematicSpec"></a>

### ImageFactorySchematicSpec
ImageFactorySchematicSpec describes Image Factory schematic information.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| schematic_id | [string](#string) |  |  |
| flavor | [string](#string) |  |  |
| apiurl | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.KernelCmdlineSpec"></a>

### KernelCmdlineSpec
KernelCmdlineSpec presents kernel command line (contents of /proc/cmdline).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cmdline | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.KernelModuleSpecSpec"></a>

### KernelModuleSpecSpec
KernelModuleSpecSpec describes Linux kernel module to load.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| parameters | [string](#string) | repeated |  |






<a name="talos.resource.definitions.runtime.KernelModuleStatusSpec"></a>

### KernelModuleStatusSpec
KernelModuleStatusSpec represents the status of a Linux kernel module.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [talos.resource.definitions.enums.RuntimeKernelModuleType](#talos.resource.definitions.enums.RuntimeKernelModuleType) |  | Type indicates whether the kernel module is built-in or dynamically loaded. |
| size | [int64](#int64) |  | Size is the size of the kernel module in bytes. |
| reference_count | [int64](#int64) |  | ReferenceCount is the number of references to this kernel module. |
| dependencies | [string](#string) | repeated | Dependencies lists the names of kernel modules that this module depends on. |
| state | [talos.resource.definitions.enums.RuntimeKernelModuleState](#talos.resource.definitions.enums.RuntimeKernelModuleState) |  | State is the operational state of the kernel module. |
| address | [string](#string) |  | Address is the memory address where the kernel module is loaded (if applicable). |






<a name="talos.resource.definitions.runtime.KernelParamSpecSpec"></a>

### KernelParamSpecSpec
KernelParamSpecSpec describes status of the defined sysctls.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| value | [string](#string) |  |  |
| ignore_errors | [bool](#bool) |  |  |






<a name="talos.resource.definitions.runtime.KernelParamStatusSpec"></a>

### KernelParamStatusSpec
KernelParamStatusSpec describes status of the defined sysctls.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| current | [string](#string) |  |  |
| default | [string](#string) |  |  |
| unsupported | [bool](#bool) |  |  |






<a name="talos.resource.definitions.runtime.KmsgLogConfigSpec"></a>

### KmsgLogConfigSpec
KmsgLogConfigSpec describes configuration for kmsg log streaming.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| destinations | [common.URL](#common.URL) | repeated | Destinations is retained for compatibility with clients which do not support tagged destinations. |
| tagged_destinations | [KmsgLogDestination](#talos.resource.definitions.runtime.KmsgLogDestination) | repeated | TaggedDestinations associates each endpoint with its dedicated extra tags. |






<a name="talos.resource.definitions.runtime.KmsgLogDestination"></a>

### KmsgLogDestination
KmsgLogDestination configures a destination for kernel message logs.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [common.URL](#common.URL) |  |  |
| extra_tags | [KmsgLogDestination.ExtraTagsEntry](#talos.resource.definitions.runtime.KmsgLogDestination.ExtraTagsEntry) | repeated |  |






<a name="talos.resource.definitions.runtime.KmsgLogDestination.ExtraTagsEntry"></a>

### KmsgLogDestination.ExtraTagsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |







<a name="talos.resource.definitions.runtime.MachineStatusSpec"></a>

### MachineStatusSpec
MachineStatusSpec describes status of the defined sysctls.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| stage | [talos.resource.definitions.enums.RuntimeMachineStage](#talos.resource.definitions.enums.RuntimeMachineStage) |  |  |
| status | [MachineStatusStatus](#talos.resource.definitions.runtime.MachineStatusStatus) |  |  |






<a name="talos.resource.definitions.runtime.MachineStatusStatus"></a>

### MachineStatusStatus
MachineStatusStatus describes machine current status at the stage.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  |  |
| unmet_conditions | [UnmetCondition](#talos.resource.definitions.runtime.UnmetCondition) | repeated |  |






<a name="talos.resource.definitions.runtime.MaintenanceServiceConfigSpec"></a>

### MaintenanceServiceConfigSpec
MaintenanceServiceConfigSpec describes configuration for maintenance service API.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| listen_address | [string](#string) |  |  |
| reachable_addresses | [common.NetIP](#common.NetIP) | repeated |  |
| sidero_link_interface | [string](#string) |  | SideroLinkInterface is the name of the SideroLink interface the service is bound to.<br><br>If set, the service accepts connections only via this interface. |
| sidero_link_interface_index | [uint32](#uint32) |  | SideroLinkInterfaceIndex is the index of the SideroLink interface. |






<a name="talos.resource.definitions.runtime.MetaKeySpec"></a>

### MetaKeySpec
MetaKeySpec describes status of the defined sysctls.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.MetaLoadedSpec"></a>

### MetaLoadedSpec
MetaLoadedSpec is the spec for meta loaded. The Done field is always true when resource exists.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| done | [bool](#bool) |  |  |






<a name="talos.resource.definitions.runtime.MountStatusSpec"></a>

### MountStatusSpec
MountStatusSpec describes status of the defined sysctls.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| source | [string](#string) |  |  |
| target | [string](#string) |  |  |
| filesystem_type | [string](#string) |  |  |
| options | [string](#string) | repeated |  |
| encrypted | [bool](#bool) |  |  |
| encryption_providers | [string](#string) | repeated |  |






<a name="talos.resource.definitions.runtime.OOMActionSpec"></a>

### OOMActionSpec
OOMActionSpec describes the OOM action record resource properties.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| trigger_context | [string](#string) |  |  |
| score | [double](#double) |  |  |
| processes | [string](#string) | repeated |  |






<a name="talos.resource.definitions.runtime.PlatformMetadataSpec"></a>

### PlatformMetadataSpec
PlatformMetadataSpec describes platform metadata properties.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| platform | [string](#string) |  |  |
| hostname | [string](#string) |  |  |
| region | [string](#string) |  |  |
| zone | [string](#string) |  |  |
| instance_type | [string](#string) |  |  |
| instance_id | [string](#string) |  |  |
| provider_id | [string](#string) |  |  |
| spot | [bool](#bool) |  |  |
| internal_dns | [string](#string) |  |  |
| external_dns | [string](#string) |  |  |
| tags | [PlatformMetadataSpec.TagsEntry](#talos.resource.definitions.runtime.PlatformMetadataSpec.TagsEntry) | repeated |  |






<a name="talos.resource.definitions.runtime.PlatformMetadataSpec.TagsEntry"></a>

### PlatformMetadataSpec.TagsEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.SBOMItemSpec"></a>

### SBOMItemSpec
SBOMItemSpec describes the SBOM item resource properties.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| version | [string](#string) |  |  |
| license | [string](#string) |  |  |
| cp_es | [string](#string) | repeated |  |
| pur_ls | [string](#string) | repeated |  |
| extension | [bool](#bool) |  |  |






<a name="talos.resource.definitions.runtime.SecurityStateSpec"></a>

### SecurityStateSpec
SecurityStateSpec describes the security state resource properties.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| secure_boot | [bool](#bool) |  |  |
| uki_signing_key_fingerprint | [string](#string) |  |  |
| pcr_signing_key_fingerprint | [string](#string) |  |  |
| se_linux_state | [talos.resource.definitions.enums.RuntimeSELinuxState](#talos.resource.definitions.enums.RuntimeSELinuxState) |  |  |
| booted_with_uki | [bool](#bool) |  |  |
| fips_state | [talos.resource.definitions.enums.RuntimeFIPSState](#talos.resource.definitions.enums.RuntimeFIPSState) |  |  |
| module_signature_enforced | [bool](#bool) |  |  |
| lockdown_state | [talos.resource.definitions.enums.RuntimeLockdownState](#talos.resource.definitions.enums.RuntimeLockdownState) |  |  |
| secure_boot_authority_fingerprints | [string](#string) | repeated | SecureBootAuthorityFingerprints are the fingerprints of the `db` certificates which the firmware used to authorize the images loaded in this boot, as recorded in PCR 7. |
| se_linux_categories | [bool](#bool) |  | SELinuxCategories is set when SELinux is enabled and workloads are labeled with MCS categories. |






<a name="talos.resource.definitions.runtime.ServicePIDSpec"></a>

### ServicePIDSpec
ServicePIDSpec is the spec for the service PID.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pid | [int32](#int32) |  | PID is the host PID of the service. |
| mount_namespace | [string](#string) |  | MountNamespace is the mount namespace of the service. |






<a name="talos.resource.definitions.runtime.TrustdServiceConfigSpec"></a>

### TrustdServiceConfigSpec
TrustdServiceConfigSpec describes configuration for Talos trustd service.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| listen_addresses | [common.NetIP](#common.NetIP) | repeated | ListenAddresses is the list of IP addresses (without a port) trustd listens on.<br><br>trustd listens on the fixed trustd port on each of the addresses. The list is derived from the routed node addresses, so it never contains SideroLink addresses, which allows other services (e.g. Omni) to use the trustd port on the SideroLink addresses. |






<a name="talos.resource.definitions.runtime.UnattendedInstallStatusSpec"></a>

### UnattendedInstallStatusSpec
UnattendedInstallStatusSpec describes the unattended install status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image | [string](#string) |  |  |
| phase | [talos.resource.definitions.enums.RuntimeUnattendedInstallPhase](#talos.resource.definitions.enums.RuntimeUnattendedInstallPhase) |  |  |
| error | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.UniqueMachineTokenSpec"></a>

### UniqueMachineTokenSpec
UniqueMachineTokenSpec is the spec for the machine unique token. Token can be empty if machine wasn't assigned any.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| token | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.UnmetCondition"></a>

### UnmetCondition
UnmetCondition is a failure which prevents machine from being ready at the stage.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| reason | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.VersionSpec"></a>

### VersionSpec
VersionSpec describes version of Talos.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| version | [string](#string) |  |  |
| name | [string](#string) |  |  |






<a name="talos.resource.definitions.runtime.WatchdogTimerConfigSpec"></a>

### WatchdogTimerConfigSpec
WatchdogTimerConfigSpec describes configuration of watchdog timer.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  |  |
| timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |






<a name="talos.resource.definitions.runtime.WatchdogTimerStatusSpec"></a>

### WatchdogTimerStatusSpec
WatchdogTimerStatusSpec describes configuration of watchdog timer.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  |  |
| timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| feed_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |






<a name="talos.resource.definitions.runtime.WorkloadMemorySpecSpec"></a>

### WorkloadMemorySpecSpec
WorkloadMemorySpecSpec describes the desired memory.max for each workload root, in bytes.

Zero means the root is not limited; roots are independent. Omitted Talos-owned roots are capped at
MemoryCapacity minus MemoryReserved.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| talos_containers_limit | [uint64](#uint64) |  |  |
| virtual_machines_limit | [uint64](#uint64) |  |  |
| memory_capacity | [uint64](#uint64) |  | MemoryCapacity is the host memory the limits were resolved against; the kubelet resolves a kubepods limit against it as well. |
| memory_reserved | [uint64](#uint64) |  | MemoryReserved is the host memory left out of the limits. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/network/network.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/network/network.proto



<a name="talos.resource.definitions.network.AddressSpecSpec"></a>

### AddressSpecSpec
AddressSpecSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| link_name | [string](#string) |  |  |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| scope | [talos.resource.definitions.enums.NethelpersScope](#talos.resource.definitions.enums.NethelpersScope) |  |  |
| flags | [uint32](#uint32) |  |  |
| announce_with_arp | [bool](#bool) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |
| priority | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.AddressStatusSpec"></a>

### AddressStatusSpec
AddressStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| local | [common.NetIP](#common.NetIP) |  |  |
| broadcast | [common.NetIP](#common.NetIP) |  |  |
| anycast | [common.NetIP](#common.NetIP) |  |  |
| multicast | [common.NetIP](#common.NetIP) |  |  |
| link_index | [uint32](#uint32) |  |  |
| link_name | [string](#string) |  |  |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| scope | [talos.resource.definitions.enums.NethelpersScope](#talos.resource.definitions.enums.NethelpersScope) |  |  |
| flags | [uint32](#uint32) |  |  |
| priority | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.BGPBFDConfigSpec"></a>

### BGPBFDConfigSpec
BGPBFDConfigSpec contains BFD parameters for a BGP neighbor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| transmit_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| receive_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| detect_multiplier | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.BGPGracefulRestartConfigSpec"></a>

### BGPGracefulRestartConfigSpec
BGPGracefulRestartConfigSpec contains BGP graceful restart helper parameters for a BGP neighbor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| notification | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.BGPImportRouteSpec"></a>

### BGPImportRouteSpec
BGPImportRouteSpec selects routes learned by another BGP instance for one-way import.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| bgp_instance | [string](#string) |  |  |
| prefixes | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |






<a name="talos.resource.definitions.network.BGPInstanceConfigSpec"></a>

### BGPInstanceConfigSpec
BGPInstanceConfigSpec contains the resolved runtime configuration for a BGP routing instance.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| local_asn | [uint32](#uint32) |  |  |
| router_id | [common.NetIP](#common.NetIP) |  |  |
| route_source | [common.NetIP](#common.NetIP) |  |  |
| advertise_links | [string](#string) | repeated |  |
| multipath | [bool](#bool) |  |  |
| max_paths | [uint32](#uint32) |  |  |
| neighbors | [BGPNeighborConfigSpec](#talos.resource.definitions.network.BGPNeighborConfigSpec) | repeated |  |
| vrf | [string](#string) |  |  |
| vrf_table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |
| import_routes | [BGPImportRouteSpec](#talos.resource.definitions.network.BGPImportRouteSpec) | repeated |  |
| install_routes | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.BGPNeighborConfigSpec"></a>

### BGPNeighborConfigSpec
BGPNeighborConfigSpec contains the runtime configuration for a BGP neighbor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address | [common.NetIP](#common.NetIP) |  |  |
| link | [string](#string) |  |  |
| peer_asn | [uint32](#uint32) |  |  |
| hold_time | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| bfd | [BGPBFDConfigSpec](#talos.resource.definitions.network.BGPBFDConfigSpec) |  |  |
| local_asn | [uint32](#uint32) |  |  |
| passive | [bool](#bool) |  |  |
| auth_password | [string](#string) |  |  |
| ebgp_multi_hop | [uint32](#uint32) |  |  |
| graceful_restart | [BGPGracefulRestartConfigSpec](#talos.resource.definitions.network.BGPGracefulRestartConfigSpec) |  | GracefulRestart enables graceful restart helper mode when set. |






<a name="talos.resource.definitions.network.BGPPeerStatusSpec"></a>

### BGPPeerStatusSpec
BGPPeerStatusSpec describes the status of a BGP peering session.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| peer | [string](#string) |  |  |
| local_asn | [uint32](#uint32) |  |  |
| peer_asn | [uint32](#uint32) |  |  |
| state | [talos.resource.definitions.enums.NethelpersBGPSessionState](#talos.resource.definitions.enums.NethelpersBGPSessionState) |  |  |
| router_id | [common.NetIP](#common.NetIP) |  |  |
| since | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |
| received | [uint32](#uint32) |  |  |
| advertised | [uint32](#uint32) |  |  |
| accepted | [uint32](#uint32) |  |  |
| bfd_state | [string](#string) |  |  |
| instance | [string](#string) |  |  |
| graceful_restart | [bool](#bool) |  | GracefulRestart is true when graceful restart was negotiated for at least one address family. |
| peer_restarting | [bool](#bool) |  | PeerRestarting is true while routes learned from the restarting peer are retained as stale. |






<a name="talos.resource.definitions.network.BondMasterSpec"></a>

### BondMasterSpec
BondMasterSpec describes bond settings if Kind == "bond".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [talos.resource.definitions.enums.NethelpersBondMode](#talos.resource.definitions.enums.NethelpersBondMode) |  | Mode specifies the bonding policy |
| hash_policy | [talos.resource.definitions.enums.NethelpersBondXmitHashPolicy](#talos.resource.definitions.enums.NethelpersBondXmitHashPolicy) |  | HashPolicy selects the transmit hash policy to use for slave selection. |
| lacp_rate | [talos.resource.definitions.enums.NethelpersLACPRate](#talos.resource.definitions.enums.NethelpersLACPRate) |  | LACPRate specifies the rate at which LACPDU frames are sent. |
| arp_validate | [talos.resource.definitions.enums.NethelpersARPValidate](#talos.resource.definitions.enums.NethelpersARPValidate) |  | ARPValidate specifies whether or not ARP probes and replies should be validated. |
| arp_all_targets | [talos.resource.definitions.enums.NethelpersARPAllTargets](#talos.resource.definitions.enums.NethelpersARPAllTargets) |  | ARPAllTargets specifies whether ARP probes should be sent to any or all targets. |
| primary_index | [uint32](#uint32) |  | PrimaryIndex is a device index specifying which slave is the primary device.<br><br>This is the resolved form of Primary: it is what the kernel reports back, and it is filled in by the link spec controller right before applying the settings. Configuration layers should set Primary instead, as interface indexes are not stable. |
| primary_reselect | [talos.resource.definitions.enums.NethelpersPrimaryReselect](#talos.resource.definitions.enums.NethelpersPrimaryReselect) |  | PrimaryReselect specifies the policy under which the primary slave should be reselected. |
| fail_over_mac | [talos.resource.definitions.enums.NethelpersFailOverMAC](#talos.resource.definitions.enums.NethelpersFailOverMAC) |  | FailOverMac whether active-backup mode should set all slaves to the same MAC address at enslavement, when enabled, or perform special handling. |
| ad_select | [talos.resource.definitions.enums.NethelpersADSelect](#talos.resource.definitions.enums.NethelpersADSelect) |  | ADSelect specifies the aggregate selection policy for 802.3ad. |
| mii_mon | [uint32](#uint32) |  | MIIMon is the link monitoring frequency in milliseconds. |
| up_delay | [uint32](#uint32) |  | UpDelay is the time, in milliseconds, to wait before enabling a slave after a link recovery has been detected. |
| down_delay | [uint32](#uint32) |  | DownDelay is the time, in milliseconds, to wait before disabling a slave after a link failure has been detected. |
| arp_interval | [uint32](#uint32) |  | ARPInterval is the ARP link monitoring frequency in milliseconds. |
| resend_igmp | [uint32](#uint32) |  | ResendIGMP specifies the number of times IGMP packets should be resent. |
| min_links | [uint32](#uint32) |  | MinLinks specifies the minimum number of active links to assert carrier. |
| lp_interval | [uint32](#uint32) |  | LPInterval specifies the number of seconds between instances where the bonding driver sends learning packets to each slave's peer switch. |
| packets_per_slave | [uint32](#uint32) |  | PacketsPerSlave specifies the number of packets to transmit through a slave before moving to the next one. |
| num_peer_notif | [uint32](#uint32) |  | NumPeerNotif specifies the number of peer notifications (gratuitous ARPs and unsolicited IPv6 Neighbor Advertisements) to be issued after a failover event. |
| tlb_dynamic_lb | [uint32](#uint32) |  | TLBDynamicLB specifies if dynamic shuffling of flows is enabled in tlb or alb mode. |
| all_slaves_active | [uint32](#uint32) |  | AllSlavesActive specifies that duplicate frames (received on inactive ports) should be dropped (0) or delivered (1). |
| use_carrier | [bool](#bool) |  | UseCarrier specifies whether or not miimon should use MII or ETHTOOL. |
| ad_actor_sys_prio | [uint32](#uint32) |  | ADActorSysPrio is the actor system priority for 802.3ad. |
| ad_user_port_key | [uint32](#uint32) |  | ADUserPortKey is the user port key (upper 10 bits) for 802.3ad. |
| peer_notify_delay | [uint32](#uint32) |  | PeerNotifyDelay is the delay, in milliseconds, between each peer notification. |
| arpip_targets | [common.NetIP](#common.NetIP) | repeated | ARPIPTargets is the list of IP addresses to use for ARP link monitoring when ARPInterval is set.<br><br>Maximum of 16 targets are supported. |
| nsip6_targets | [common.NetIP](#common.NetIP) | repeated | NSIP6Targets is the list of IPv6 addresses to use for NS link monitoring when ARPInterval is set.<br><br>Maximum of 16 targets are supported. |
| adlacp_active | [talos.resource.definitions.enums.NethelpersADLACPActive](#talos.resource.definitions.enums.NethelpersADLACPActive) |  | ADLACPActive specifies whether to send LACPDU frames periodically. |
| missed_max | [uint32](#uint32) |  | MissedMax is the number of arp_interval monitor checks that must fail in order for an interface to be marked down by the ARP monitor. |
| primary | [string](#string) |  | Primary is the name of the slave link which should be used as the primary device.<br><br>Only meaningful for the active-backup, balance-tlb and balance-alb modes. |






<a name="talos.resource.definitions.network.BondSlave"></a>

### BondSlave
BondSlave contains a bond's master name and slave index.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| master_name | [string](#string) |  | MasterName indicates master link for enslaved bonded interfaces. |
| slave_index | [int64](#int64) |  | SlaveIndex indicates a slave's position in bond. |






<a name="talos.resource.definitions.network.BridgeMasterSpec"></a>

### BridgeMasterSpec
BridgeMasterSpec describes bridge settings if Kind == "bridge".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| stp | [STPSpec](#talos.resource.definitions.network.STPSpec) |  |  |
| vlan | [BridgeVLANSpec](#talos.resource.definitions.network.BridgeVLANSpec) |  |  |






<a name="talos.resource.definitions.network.BridgeSlave"></a>

### BridgeSlave
BridgeSlave contains the name of the master bridge of a bridged interface


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| master_name | [string](#string) |  | MasterName indicates master link for enslaved bridged interfaces. |






<a name="talos.resource.definitions.network.BridgeVLANSpec"></a>

### BridgeVLANSpec
BridgeVLANSpec describes VLAN settings of a bridge.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| filtering_enabled | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.ClientIdentifierSpec"></a>

### ClientIdentifierSpec
ClientIdentifierSpec is a shared DHCP4/DHCP6 client identifier spec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client_identifier | [talos.resource.definitions.enums.NethelpersClientIdentifier](#talos.resource.definitions.enums.NethelpersClientIdentifier) |  |  |
| duid_raw_hex | [string](#string) |  |  |






<a name="talos.resource.definitions.network.DHCP4OperatorSpec"></a>

### DHCP4OperatorSpec
DHCP4OperatorSpec describes DHCP4 operator options.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| route_metric | [uint32](#uint32) |  |  |
| skip_hostname_request | [bool](#bool) |  |  |
| client_identifier | [ClientIdentifierSpec](#talos.resource.definitions.network.ClientIdentifierSpec) |  |  |
| skip_routes | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.DHCP6OperatorSpec"></a>

### DHCP6OperatorSpec
DHCP6OperatorSpec describes DHCP6 operator options.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| route_metric | [uint32](#uint32) |  |  |
| skip_hostname_request | [bool](#bool) |  |  |
| client_identifier | [ClientIdentifierSpec](#talos.resource.definitions.network.ClientIdentifierSpec) |  |  |






<a name="talos.resource.definitions.network.DNSResolveCacheSpec"></a>

### DNSResolveCacheSpec
DNSResolveCacheSpec describes DNS servers status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| status | [string](#string) |  |  |






<a name="talos.resource.definitions.network.EthernetChannelsSpec"></a>

### EthernetChannelsSpec
EthernetChannelsSpec describes config of Ethernet channels.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx | [uint32](#uint32) |  |  |
| tx | [uint32](#uint32) |  |  |
| other | [uint32](#uint32) |  |  |
| combined | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.EthernetChannelsStatus"></a>

### EthernetChannelsStatus
EthernetChannelsStatus describes status of Ethernet channels.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx_max | [uint32](#uint32) |  | Read-only settings. |
| tx_max | [uint32](#uint32) |  |  |
| other_max | [uint32](#uint32) |  |  |
| combined_max | [uint32](#uint32) |  |  |
| rx | [uint32](#uint32) |  | Current settings (read-write). |
| tx | [uint32](#uint32) |  |  |
| other | [uint32](#uint32) |  |  |
| combined | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.EthernetFeatureStatus"></a>

### EthernetFeatureStatus
EthernetFeatureStatus describes status of Ethernet features.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| status | [string](#string) |  |  |






<a name="talos.resource.definitions.network.EthernetFlowControlSpec"></a>

### EthernetFlowControlSpec
EthernetFlowControlSpec describes config of Ethernet flow control.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx | [bool](#bool) |  |  |
| tx | [bool](#bool) |  |  |
| autoneg | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetFlowControlStatus"></a>

### EthernetFlowControlStatus
EthernetFlowControlStatus describes status of Ethernet flow control.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx | [bool](#bool) |  |  |
| tx | [bool](#bool) |  |  |
| autoneg | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetRingsSpec"></a>

### EthernetRingsSpec
EthernetRingsSpec describes config of Ethernet rings.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx | [uint32](#uint32) |  |  |
| rx_mini | [uint32](#uint32) |  |  |
| rx_jumbo | [uint32](#uint32) |  |  |
| tx | [uint32](#uint32) |  |  |
| rx_buf_len | [uint32](#uint32) |  |  |
| cqe_size | [uint32](#uint32) |  |  |
| tx_push | [bool](#bool) |  |  |
| rx_push | [bool](#bool) |  |  |
| tx_push_buf_len | [uint32](#uint32) |  |  |
| tcp_data_split | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetRingsStatus"></a>

### EthernetRingsStatus
EthernetRingsStatus describes status of Ethernet rings.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rx_max | [uint32](#uint32) |  | Read-only settings. |
| rx_mini_max | [uint32](#uint32) |  |  |
| rx_jumbo_max | [uint32](#uint32) |  |  |
| tx_max | [uint32](#uint32) |  |  |
| tx_push_buf_len_max | [uint32](#uint32) |  |  |
| rx | [uint32](#uint32) |  | Current settings (read-write). |
| rx_mini | [uint32](#uint32) |  |  |
| rx_jumbo | [uint32](#uint32) |  |  |
| tx | [uint32](#uint32) |  |  |
| rx_buf_len | [uint32](#uint32) |  |  |
| cqe_size | [uint32](#uint32) |  |  |
| tx_push | [bool](#bool) |  |  |
| rx_push | [bool](#bool) |  |  |
| tx_push_buf_len | [uint32](#uint32) |  |  |
| tcp_data_split | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetSpecSpec"></a>

### EthernetSpecSpec
EthernetSpecSpec describes config of Ethernet link.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| rings | [EthernetRingsSpec](#talos.resource.definitions.network.EthernetRingsSpec) |  |  |
| features | [EthernetSpecSpec.FeaturesEntry](#talos.resource.definitions.network.EthernetSpecSpec.FeaturesEntry) | repeated |  |
| channels | [EthernetChannelsSpec](#talos.resource.definitions.network.EthernetChannelsSpec) |  |  |
| wake_on_lan | [talos.resource.definitions.enums.NethelpersWOLMode](#talos.resource.definitions.enums.NethelpersWOLMode) | repeated |  |
| flow_control | [EthernetFlowControlSpec](#talos.resource.definitions.network.EthernetFlowControlSpec) |  |  |
| link_name | [string](#string) |  |  |
| from_selector | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetSpecSpec.FeaturesEntry"></a>

### EthernetSpecSpec.FeaturesEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.EthernetStatusSpec"></a>

### EthernetStatusSpec
EthernetStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| link_state | [bool](#bool) |  |  |
| speed_megabits | [int64](#int64) |  |  |
| port | [talos.resource.definitions.enums.NethelpersPort](#talos.resource.definitions.enums.NethelpersPort) |  |  |
| duplex | [talos.resource.definitions.enums.NethelpersDuplex](#talos.resource.definitions.enums.NethelpersDuplex) |  |  |
| our_modes | [string](#string) | repeated |  |
| peer_modes | [string](#string) | repeated |  |
| rings | [EthernetRingsStatus](#talos.resource.definitions.network.EthernetRingsStatus) |  |  |
| features | [EthernetFeatureStatus](#talos.resource.definitions.network.EthernetFeatureStatus) | repeated |  |
| channels | [EthernetChannelsStatus](#talos.resource.definitions.network.EthernetChannelsStatus) |  |  |
| wake_on_lan | [talos.resource.definitions.enums.NethelpersWOLMode](#talos.resource.definitions.enums.NethelpersWOLMode) | repeated |  |
| flow_control | [EthernetFlowControlStatus](#talos.resource.definitions.network.EthernetFlowControlStatus) |  |  |






<a name="talos.resource.definitions.network.HTTPProbeSpec"></a>

### HTTPProbeSpec
HTTPProbeSpec describes the HTTP Probe.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| url | [common.URL](#common.URL) |  | URL to probe: http:// or https:// URL. |
| timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  | Timeout for the probe. |






<a name="talos.resource.definitions.network.HardwareAddrSpec"></a>

### HardwareAddrSpec
HardwareAddrSpec describes spec for the link.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name defines link name |
| hardware_addr | [bytes](#bytes) |  | Hardware address |






<a name="talos.resource.definitions.network.HostDNSConfigSpec"></a>

### HostDNSConfigSpec
HostDNSConfigSpec describes host DNS config.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |
| listen_addresses | [common.NetIPPort](#common.NetIPPort) | repeated |  |
| service_host_dns_address | [common.NetIP](#common.NetIP) |  |  |
| resolve_member_names | [bool](#bool) |  |  |
| service_host_dns_address_v6 | [common.NetIP](#common.NetIP) |  |  |
| log_level | [string](#string) |  |  |






<a name="talos.resource.definitions.network.HostnameSpecSpec"></a>

### HostnameSpecSpec
HostnameSpecSpec describes node hostname.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hostname | [string](#string) |  |  |
| domainname | [string](#string) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |






<a name="talos.resource.definitions.network.HostnameStatusSpec"></a>

### HostnameStatusSpec
HostnameStatusSpec describes node hostname.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hostname | [string](#string) |  |  |
| domainname | [string](#string) |  |  |






<a name="talos.resource.definitions.network.LLDPNeighborSpec"></a>

### LLDPNeighborSpec
LLDPNeighborSpec describes the advertised identity of one neighbor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| chassis_id | [string](#string) |  |  |
| system_name | [string](#string) |  |  |
| system_description | [string](#string) |  |  |
| port_id | [string](#string) |  |  |
| port_description | [string](#string) |  |  |
| management_addresses | [string](#string) | repeated |  |
| vlans | [LLDPVLANSpec](#talos.resource.definitions.network.LLDPVLANSpec) | repeated |  |






<a name="talos.resource.definitions.network.LLDPNeighborStatusSpec"></a>

### LLDPNeighborStatusSpec
LLDPNeighborStatusSpec contains LLDP neighbors observed on a link.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| neighbors | [LLDPNeighborSpec](#talos.resource.definitions.network.LLDPNeighborSpec) | repeated |  |






<a name="talos.resource.definitions.network.LLDPOperatorSpec"></a>

### LLDPOperatorSpec
LLDPOperatorSpec describes LLDP operator options.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| link_index | [uint32](#uint32) |  | LinkIndex is the kernel index of the link the operator listens on.<br><br>The packet socket is bound to the interface when it is opened, so a device replaced under the same name has to be picked up as a different operator instance. |






<a name="talos.resource.definitions.network.LLDPVLANSpec"></a>

### LLDPVLANSpec
LLDPVLANSpec describes an advertised VLAN.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| name | [string](#string) |  |  |






<a name="talos.resource.definitions.network.LinkAliasSpecSpec"></a>

### LinkAliasSpecSpec
LinkAliasSpecSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| alias | [string](#string) |  |  |






<a name="talos.resource.definitions.network.LinkRefreshSpec"></a>

### LinkRefreshSpec
LinkRefreshSpec is used to force refresh LinkStatus on link changes.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| generation | [int64](#int64) |  |  |






<a name="talos.resource.definitions.network.LinkSpecSpec"></a>

### LinkSpecSpec
LinkSpecSpec describes spec for the link.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name defines link name |
| logical | [bool](#bool) |  | Logical describes if the interface should be created on the fly if it doesn't exist. |
| up | [bool](#bool) |  | If Up is true, bring interface up, otherwise bring interface down.<br><br>TODO: make *bool ? |
| mtu | [uint32](#uint32) |  | Interface MTU (always applies). |
| kind | [string](#string) |  | Kind and Type are only required for Logical interfaces. |
| type | [talos.resource.definitions.enums.NethelpersLinkType](#talos.resource.definitions.enums.NethelpersLinkType) |  |  |
| parent_name | [string](#string) |  | ParentName indicates link parent for VLAN interfaces. |
| bond_slave | [BondSlave](#talos.resource.definitions.network.BondSlave) |  | BondSlave contains bond slave configuration for interfaces enslaved to a bond. |
| bridge_slave | [BridgeSlave](#talos.resource.definitions.network.BridgeSlave) |  | BridgeSlave carries bridge slave details for bridged interfaces. |
| vlan | [VLANSpec](#talos.resource.definitions.network.VLANSpec) |  | These structures are present depending on "Kind" for Logical interfaces. |
| bond_master | [BondMasterSpec](#talos.resource.definitions.network.BondMasterSpec) |  |  |
| bridge_master | [BridgeMasterSpec](#talos.resource.definitions.network.BridgeMasterSpec) |  |  |
| wireguard | [WireguardSpec](#talos.resource.definitions.network.WireguardSpec) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  | Configuration layer. |
| hardware_address | [bytes](#bytes) |  | Override hardware (MAC) address (if supported). |
| multicast | [bool](#bool) |  | Multicast indicates whether the multicast flag should be set on the interface to the value. |
| vrf_master | [VRFMasterSpec](#talos.resource.definitions.network.VRFMasterSpec) |  |  |
| vrf_slave | [VRFSlave](#talos.resource.definitions.network.VRFSlave) |  | VRFSlave carries VRF slave details for interfaces in a VRF. |
| veth | [VethSpec](#talos.resource.definitions.network.VethSpec) |  |  |
| mac_vlan | [MacVLANSpec](#talos.resource.definitions.network.MacVLANSpec) |  |  |
| vxlan | [VXLANSpec](#talos.resource.definitions.network.VXLANSpec) |  |  |






<a name="talos.resource.definitions.network.LinkStatusSpec"></a>

### LinkStatusSpec
LinkStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| index | [uint32](#uint32) |  |  |
| type | [talos.resource.definitions.enums.NethelpersLinkType](#talos.resource.definitions.enums.NethelpersLinkType) |  |  |
| link_index | [uint32](#uint32) |  |  |
| flags | [uint32](#uint32) |  |  |
| hardware_addr | [bytes](#bytes) |  |  |
| broadcast_addr | [bytes](#bytes) |  |  |
| mtu | [uint32](#uint32) |  |  |
| queue_disc | [string](#string) |  |  |
| master_index | [uint32](#uint32) |  |  |
| operational_state | [talos.resource.definitions.enums.NethelpersOperationalState](#talos.resource.definitions.enums.NethelpersOperationalState) |  |  |
| kind | [string](#string) |  |  |
| slave_kind | [string](#string) |  |  |
| bus_path | [string](#string) |  |  |
| pciid | [string](#string) |  |  |
| driver | [string](#string) |  |  |
| driver_version | [string](#string) |  |  |
| firmware_version | [string](#string) |  |  |
| product_id | [string](#string) |  |  |
| vendor_id | [string](#string) |  |  |
| product | [string](#string) |  |  |
| vendor | [string](#string) |  |  |
| link_state | [bool](#bool) |  | Fields coming from ethtool API. |
| speed_megabits | [int64](#int64) |  |  |
| port | [talos.resource.definitions.enums.NethelpersPort](#talos.resource.definitions.enums.NethelpersPort) |  |  |
| duplex | [talos.resource.definitions.enums.NethelpersDuplex](#talos.resource.definitions.enums.NethelpersDuplex) |  |  |
| vlan | [VLANSpec](#talos.resource.definitions.network.VLANSpec) |  | Following fields are only populated with respective Kind. |
| bridge_master | [BridgeMasterSpec](#talos.resource.definitions.network.BridgeMasterSpec) |  |  |
| bond_master | [BondMasterSpec](#talos.resource.definitions.network.BondMasterSpec) |  |  |
| wireguard | [WireguardSpec](#talos.resource.definitions.network.WireguardSpec) |  |  |
| permanent_addr | [bytes](#bytes) |  |  |
| alias | [string](#string) |  | Fields coming from rtnetlink API. |
| alt_names | [string](#string) | repeated |  |
| vrf_master | [VRFMasterSpec](#talos.resource.definitions.network.VRFMasterSpec) |  |  |
| veth | [VethSpec](#talos.resource.definitions.network.VethSpec) |  |  |
| mac_vlan | [MacVLANSpec](#talos.resource.definitions.network.MacVLANSpec) |  |  |
| vxlan | [VXLANSpec](#talos.resource.definitions.network.VXLANSpec) |  |  |






<a name="talos.resource.definitions.network.MacVLANSpec"></a>

### MacVLANSpec
MacVLANSpec describes MACVLAN settings if Kind == "macvlan".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [talos.resource.definitions.enums.NethelpersMacvlanMode](#talos.resource.definitions.enums.NethelpersMacvlanMode) |  | Mode is the MACVLAN operating mode. |






<a name="talos.resource.definitions.network.NameServerSpec"></a>

### NameServerSpec
NameServerSpec describes a single DNS nameserver with additional configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addr | [common.NetIP](#common.NetIP) |  |  |
| protocol | [talos.resource.definitions.enums.NethelpersDNSProtocol](#talos.resource.definitions.enums.NethelpersDNSProtocol) |  |  |
| tls_server_name | [string](#string) |  |  |






<a name="talos.resource.definitions.network.NfTablesAddressMatch"></a>

### NfTablesAddressMatch
NfTablesAddressMatch describes the match on the IP address.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| include_subnets | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| exclude_subnets | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| invert | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.NfTablesChainSpec"></a>

### NfTablesChainSpec
NfTablesChainSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| type | [string](#string) |  |  |
| hook | [talos.resource.definitions.enums.NethelpersNfTablesChainHook](#talos.resource.definitions.enums.NethelpersNfTablesChainHook) |  |  |
| priority | [talos.resource.definitions.enums.NethelpersNfTablesChainPriority](#talos.resource.definitions.enums.NethelpersNfTablesChainPriority) |  |  |
| rules | [NfTablesRule](#talos.resource.definitions.network.NfTablesRule) | repeated |  |
| policy | [talos.resource.definitions.enums.NethelpersNfTablesVerdict](#talos.resource.definitions.enums.NethelpersNfTablesVerdict) |  |  |






<a name="talos.resource.definitions.network.NfTablesClampMSS"></a>

### NfTablesClampMSS
NfTablesClampMSS describes the TCP MSS clamping operation.

MSS is limited by the `MaxMTU` so that:
- IPv4: MSS = MaxMTU - 40
- IPv6: MSS = MaxMTU - 60.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mtu | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.NfTablesConntrackStateMatch"></a>

### NfTablesConntrackStateMatch
NfTablesConntrackStateMatch describes the match on the connection tracking state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| states | [talos.resource.definitions.enums.NethelpersConntrackState](#talos.resource.definitions.enums.NethelpersConntrackState) | repeated |  |






<a name="talos.resource.definitions.network.NfTablesHopLimitMatch"></a>

### NfTablesHopLimitMatch
NfTablesHopLimitMatch describes the match on the IPv4 TTL or IPv6 hop limit.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| hop_limit | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.NfTablesICMPTypeMatch"></a>

### NfTablesICMPTypeMatch
NfTablesICMPTypeMatch describes the match on the ICMP type.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| types | [talos.resource.definitions.enums.NethelpersICMPType](#talos.resource.definitions.enums.NethelpersICMPType) | repeated |  |






<a name="talos.resource.definitions.network.NfTablesIfNameMatch"></a>

### NfTablesIfNameMatch
NfTablesIfNameMatch describes the match on the interface name.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| operator | [talos.resource.definitions.enums.NethelpersMatchOperator](#talos.resource.definitions.enums.NethelpersMatchOperator) |  |  |
| interface_names | [string](#string) | repeated |  |






<a name="talos.resource.definitions.network.NfTablesLayer4Match"></a>

### NfTablesLayer4Match
NfTablesLayer4Match describes the match on the transport layer protocol.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| protocol | [talos.resource.definitions.enums.NethelpersProtocol](#talos.resource.definitions.enums.NethelpersProtocol) |  |  |
| match_source_port | [NfTablesPortMatch](#talos.resource.definitions.network.NfTablesPortMatch) |  |  |
| match_destination_port | [NfTablesPortMatch](#talos.resource.definitions.network.NfTablesPortMatch) |  |  |
| match_icmp_type | [NfTablesICMPTypeMatch](#talos.resource.definitions.network.NfTablesICMPTypeMatch) |  |  |






<a name="talos.resource.definitions.network.NfTablesLimitMatch"></a>

### NfTablesLimitMatch
NfTablesLimitMatch describes the match on the packet rate.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| packet_rate_per_second | [uint64](#uint64) |  |  |






<a name="talos.resource.definitions.network.NfTablesMark"></a>

### NfTablesMark
NfTablesMark encodes packet mark match/update operation.

When used as a match computes the following condition:
(mark & mask) ^ xor == value

When used as an update computes the following operation:
mark = (mark & mask) ^ xor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mask | [uint32](#uint32) |  |  |
| xor | [uint32](#uint32) |  |  |
| value | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.NfTablesPortMatch"></a>

### NfTablesPortMatch
NfTablesPortMatch describes the match on the transport layer port.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ranges | [PortRange](#talos.resource.definitions.network.PortRange) | repeated |  |






<a name="talos.resource.definitions.network.NfTablesRule"></a>

### NfTablesRule
NfTablesRule describes a single rule in the nftables chain.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| match_o_if_name | [NfTablesIfNameMatch](#talos.resource.definitions.network.NfTablesIfNameMatch) |  |  |
| verdict | [talos.resource.definitions.enums.NethelpersNfTablesVerdict](#talos.resource.definitions.enums.NethelpersNfTablesVerdict) |  |  |
| match_mark | [NfTablesMark](#talos.resource.definitions.network.NfTablesMark) |  |  |
| set_mark | [NfTablesMark](#talos.resource.definitions.network.NfTablesMark) |  |  |
| match_source_address | [NfTablesAddressMatch](#talos.resource.definitions.network.NfTablesAddressMatch) |  |  |
| match_destination_address | [NfTablesAddressMatch](#talos.resource.definitions.network.NfTablesAddressMatch) |  |  |
| match_layer4 | [NfTablesLayer4Match](#talos.resource.definitions.network.NfTablesLayer4Match) |  |  |
| match_i_if_name | [NfTablesIfNameMatch](#talos.resource.definitions.network.NfTablesIfNameMatch) |  |  |
| clamp_mss | [NfTablesClampMSS](#talos.resource.definitions.network.NfTablesClampMSS) |  |  |
| match_limit | [NfTablesLimitMatch](#talos.resource.definitions.network.NfTablesLimitMatch) |  |  |
| match_conntrack_state | [NfTablesConntrackStateMatch](#talos.resource.definitions.network.NfTablesConntrackStateMatch) |  |  |
| anon_counter | [bool](#bool) |  |  |
| match_hop_limit | [NfTablesHopLimitMatch](#talos.resource.definitions.network.NfTablesHopLimitMatch) |  |  |






<a name="talos.resource.definitions.network.NodeAddressFilterSpec"></a>

### NodeAddressFilterSpec
NodeAddressFilterSpec describes a filter for NodeAddresses.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| include_subnets | [common.NetIPPrefix](#common.NetIPPrefix) | repeated | Address is skipped if it doesn't match any of the includeSubnets (if includeSubnets is not empty). |
| exclude_subnets | [common.NetIPPrefix](#common.NetIPPrefix) | repeated | Address is skipped if it matches any of the excludeSubnets. |






<a name="talos.resource.definitions.network.NodeAddressSortAlgorithmSpec"></a>

### NodeAddressSortAlgorithmSpec
NodeAddressSortAlgorithmSpec describes a filter for NodeAddresses.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| algorithm | [talos.resource.definitions.enums.NethelpersAddressSortAlgorithm](#talos.resource.definitions.enums.NethelpersAddressSortAlgorithm) |  |  |






<a name="talos.resource.definitions.network.NodeAddressSpec"></a>

### NodeAddressSpec
NodeAddressSpec describes a set of node addresses.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addresses | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| sort_algorithm | [talos.resource.definitions.enums.NethelpersAddressSortAlgorithm](#talos.resource.definitions.enums.NethelpersAddressSortAlgorithm) |  |  |






<a name="talos.resource.definitions.network.OperatorSpecSpec"></a>

### OperatorSpecSpec
OperatorSpecSpec describes operator specification.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| operator | [talos.resource.definitions.enums.NetworkOperator](#talos.resource.definitions.enums.NetworkOperator) |  |  |
| link_name | [string](#string) |  |  |
| require_up | [bool](#bool) |  |  |
| dhcp4 | [DHCP4OperatorSpec](#talos.resource.definitions.network.DHCP4OperatorSpec) |  |  |
| dhcp6 | [DHCP6OperatorSpec](#talos.resource.definitions.network.DHCP6OperatorSpec) |  |  |
| vip | [VIPOperatorSpec](#talos.resource.definitions.network.VIPOperatorSpec) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |
| lldp | [LLDPOperatorSpec](#talos.resource.definitions.network.LLDPOperatorSpec) |  |  |






<a name="talos.resource.definitions.network.PlatformConfigSpec"></a>

### PlatformConfigSpec
PlatformConfigSpec describes platform network configuration.

This structure is marshaled to STATE partition to persist cached network configuration across
reboots.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addresses | [AddressSpecSpec](#talos.resource.definitions.network.AddressSpecSpec) | repeated |  |
| links | [LinkSpecSpec](#talos.resource.definitions.network.LinkSpecSpec) | repeated |  |
| routes | [RouteSpecSpec](#talos.resource.definitions.network.RouteSpecSpec) | repeated |  |
| hostnames | [HostnameSpecSpec](#talos.resource.definitions.network.HostnameSpecSpec) | repeated |  |
| resolvers | [ResolverSpecSpec](#talos.resource.definitions.network.ResolverSpecSpec) | repeated |  |
| time_servers | [TimeServerSpecSpec](#talos.resource.definitions.network.TimeServerSpecSpec) | repeated |  |
| operators | [OperatorSpecSpec](#talos.resource.definitions.network.OperatorSpecSpec) | repeated |  |
| external_ips | [common.NetIP](#common.NetIP) | repeated |  |
| probes | [ProbeSpecSpec](#talos.resource.definitions.network.ProbeSpecSpec) | repeated |  |
| metadata | [talos.resource.definitions.runtime.PlatformMetadataSpec](#talos.resource.definitions.runtime.PlatformMetadataSpec) |  |  |






<a name="talos.resource.definitions.network.PortRange"></a>

### PortRange
PortRange describes a range of ports.

Range is [lo, hi].


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| lo | [uint32](#uint32) |  |  |
| hi | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.ProbeSpecSpec"></a>

### ProbeSpecSpec
ProbeSpecSpec describes the Probe.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| interval | [google.protobuf.Duration](#google.protobuf.Duration) |  | Interval between the probes. |
| failure_threshold | [int64](#int64) |  | FailureThreshold is the number of consecutive failures for the probe to be considered failed after having succeeded. |
| tcp | [TCPProbeSpec](#talos.resource.definitions.network.TCPProbeSpec) |  | TCP is the TCP probe spec. One of TCP or HTTP must be specified. |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  | Configuration layer. |
| http | [HTTPProbeSpec](#talos.resource.definitions.network.HTTPProbeSpec) |  | HTTP is the HTTP probe spec. One of TCP or HTTP must be specified. |






<a name="talos.resource.definitions.network.ProbeStatusSpec"></a>

### ProbeStatusSpec
ProbeStatusSpec describes the Probe.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| success | [bool](#bool) |  | Success of the check. |
| last_error | [string](#string) |  | Last error of the probe. |






<a name="talos.resource.definitions.network.ResolverSpecSpec"></a>

### ResolverSpecSpec
ResolverSpecSpec describes DNS resolvers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| dns_servers | [common.NetIP](#common.NetIP) | repeated | DNSServers is a flat list of DNS server IP addresses.<br><br>Deprecated: This field is deprecated in favor of NameServers which contain more information. |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |
| search_domains | [string](#string) | repeated |  |
| name_servers | [NameServerSpec](#talos.resource.definitions.network.NameServerSpec) | repeated | NameServers is a list of DNS servers with additional configuration. |
| search_domains_overridden | [bool](#bool) |  | SearchDomainsOverridden indicates that SearchDomains was explicitly set on the machine configuration layer and must override (rather than merge with) search domains from previous layers. This is a separate field because protobuf cannot distinguish an empty slice from an unset one, and an empty override is used to clear DHCP/platform search domains. |






<a name="talos.resource.definitions.network.ResolverStatusSpec"></a>

### ResolverStatusSpec
ResolverStatusSpec describes DNS resolvers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| dns_servers | [common.NetIP](#common.NetIP) | repeated | DNSServers is a flat list of DNS server IP addresses.<br><br>Deprecated: This field is deprecated in favor of NameServers which contain more information. |
| search_domains | [string](#string) | repeated |  |
| name_servers | [NameServerSpec](#talos.resource.definitions.network.NameServerSpec) | repeated | NameServers is a list of DNS servers with additional configuration. |






<a name="talos.resource.definitions.network.RouteNextHop"></a>

### RouteNextHop
RouteNextHop describes a single next-hop of a (possibly multipath) route.

A next-hop gateway may be in a different address family than the route destination
(e.g. an IPv4 prefix reachable via an IPv6 link-local next-hop, RFC 8950).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| gateway | [common.NetIP](#common.NetIP) |  |  |
| out_link_name | [string](#string) |  |  |
| weight | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.RouteSpecSpec"></a>

### RouteSpecSpec
RouteSpecSpec describes the route.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| destination | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| source | [common.NetIP](#common.NetIP) |  |  |
| gateway | [common.NetIP](#common.NetIP) |  |  |
| out_link_name | [string](#string) |  |  |
| table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |
| priority | [uint32](#uint32) |  |  |
| scope | [talos.resource.definitions.enums.NethelpersScope](#talos.resource.definitions.enums.NethelpersScope) |  |  |
| type | [talos.resource.definitions.enums.NethelpersRouteType](#talos.resource.definitions.enums.NethelpersRouteType) |  |  |
| flags | [uint32](#uint32) |  |  |
| protocol | [talos.resource.definitions.enums.NethelpersRouteProtocol](#talos.resource.definitions.enums.NethelpersRouteProtocol) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |
| mtu | [uint32](#uint32) |  |  |
| next_hops | [RouteNextHop](#talos.resource.definitions.network.RouteNextHop) | repeated | NextHops, when non-empty, describes a multipath (ECMP) route. The top-level Gateway and OutLinkName are left unset in that case, mirroring the kernel's RTA_GATEWAY vs RTA_MULTIPATH split. |






<a name="talos.resource.definitions.network.RouteStatusSpec"></a>

### RouteStatusSpec
RouteStatusSpec describes status of rendered secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| destination | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| source | [common.NetIP](#common.NetIP) |  |  |
| gateway | [common.NetIP](#common.NetIP) |  |  |
| out_link_index | [uint32](#uint32) |  |  |
| out_link_name | [string](#string) |  |  |
| table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |
| priority | [uint32](#uint32) |  |  |
| scope | [talos.resource.definitions.enums.NethelpersScope](#talos.resource.definitions.enums.NethelpersScope) |  |  |
| type | [talos.resource.definitions.enums.NethelpersRouteType](#talos.resource.definitions.enums.NethelpersRouteType) |  |  |
| flags | [uint32](#uint32) |  |  |
| protocol | [talos.resource.definitions.enums.NethelpersRouteProtocol](#talos.resource.definitions.enums.NethelpersRouteProtocol) |  |  |
| mtu | [uint32](#uint32) |  |  |
| next_hops | [RouteNextHop](#talos.resource.definitions.network.RouteNextHop) | repeated | NextHops is populated for multipath (ECMP) routes; the top-level Gateway/OutLink stay unset then. |






<a name="talos.resource.definitions.network.RoutingRuleSpecSpec"></a>

### RoutingRuleSpecSpec
RoutingRuleSpecSpec describes the routing rule.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| src | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| dst | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |
| priority | [uint32](#uint32) |  |  |
| action | [talos.resource.definitions.enums.NethelpersRoutingRuleAction](#talos.resource.definitions.enums.NethelpersRoutingRuleAction) |  |  |
| iif_name | [string](#string) |  |  |
| oif_name | [string](#string) |  |  |
| fw_mark | [uint32](#uint32) |  |  |
| fw_mask | [uint32](#uint32) |  |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |






<a name="talos.resource.definitions.network.RoutingRuleStatusSpec"></a>

### RoutingRuleStatusSpec
RoutingRuleStatusSpec describes the observed routing rule state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| family | [talos.resource.definitions.enums.NethelpersFamily](#talos.resource.definitions.enums.NethelpersFamily) |  |  |
| src | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| dst | [common.NetIPPrefix](#common.NetIPPrefix) |  |  |
| table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |
| priority | [uint32](#uint32) |  |  |
| action | [talos.resource.definitions.enums.NethelpersRoutingRuleAction](#talos.resource.definitions.enums.NethelpersRoutingRuleAction) |  |  |
| iif_name | [string](#string) |  |  |
| oif_name | [string](#string) |  |  |
| fw_mark | [uint32](#uint32) |  |  |
| fw_mask | [uint32](#uint32) |  |  |






<a name="talos.resource.definitions.network.STPSpec"></a>

### STPSpec
STPSpec describes Spanning Tree Protocol (STP) settings of a bridge.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| enabled | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.StaticHostSpec"></a>

### StaticHostSpec
StaticHostSpec describes addresses for a static host name.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| addresses | [common.NetIP](#common.NetIP) | repeated |  |






<a name="talos.resource.definitions.network.StatusSpec"></a>

### StatusSpec
StatusSpec describes network state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| address_ready | [bool](#bool) |  |  |
| connectivity_ready | [bool](#bool) |  |  |
| hostname_ready | [bool](#bool) |  |  |
| etc_files_ready | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.TCPProbeSpec"></a>

### TCPProbeSpec
TCPProbeSpec describes the TCP Probe.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [string](#string) |  | Endpoint to probe: host:port. |
| timeout | [google.protobuf.Duration](#google.protobuf.Duration) |  | Timeout for the probe. |






<a name="talos.resource.definitions.network.TimeServerSpecSpec"></a>

### TimeServerSpecSpec
TimeServerSpecSpec describes NTP servers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ntp_servers | [string](#string) | repeated |  |
| config_layer | [talos.resource.definitions.enums.NetworkConfigLayer](#talos.resource.definitions.enums.NetworkConfigLayer) |  |  |
| use_nts | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.TimeServerStatusSpec"></a>

### TimeServerStatusSpec
TimeServerStatusSpec describes NTP servers.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ntp_servers | [string](#string) | repeated |  |
| use_nts | [bool](#bool) |  |  |






<a name="talos.resource.definitions.network.VIPEquinixMetalSpec"></a>

### VIPEquinixMetalSpec
VIPEquinixMetalSpec describes virtual (elastic) IP settings for Equinix Metal.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| project_id | [string](#string) |  |  |
| device_id | [string](#string) |  |  |
| api_token | [string](#string) |  |  |






<a name="talos.resource.definitions.network.VIPHCloudSpec"></a>

### VIPHCloudSpec
VIPHCloudSpec describes virtual (elastic) IP settings for Hetzner Cloud.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device_id | [int64](#int64) |  |  |
| network_id | [int64](#int64) |  |  |
| api_token | [string](#string) |  |  |






<a name="talos.resource.definitions.network.VIPOperatorSpec"></a>

### VIPOperatorSpec
VIPOperatorSpec describes virtual IP operator options.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ip | [common.NetIP](#common.NetIP) |  |  |
| gratuitous_arp | [bool](#bool) |  |  |
| equinix_metal | [VIPEquinixMetalSpec](#talos.resource.definitions.network.VIPEquinixMetalSpec) |  |  |
| h_cloud | [VIPHCloudSpec](#talos.resource.definitions.network.VIPHCloudSpec) |  |  |






<a name="talos.resource.definitions.network.VLANSpec"></a>

### VLANSpec
VLANSpec describes VLAN settings if Kind == "vlan".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| vid | [uint32](#uint32) |  | VID is the vlan ID. |
| protocol | [talos.resource.definitions.enums.NethelpersVLANProtocol](#talos.resource.definitions.enums.NethelpersVLANProtocol) |  | Protocol is the vlan protocol. |






<a name="talos.resource.definitions.network.VRFMasterSpec"></a>

### VRFMasterSpec
VRFMasterSpec describes vrf settings if Kind == "vrf".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| table | [talos.resource.definitions.enums.NethelpersRoutingTable](#talos.resource.definitions.enums.NethelpersRoutingTable) |  |  |






<a name="talos.resource.definitions.network.VRFSlave"></a>

### VRFSlave
VRFSlave contains the name of the master vrf for an interface


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| master_name | [string](#string) |  |  |






<a name="talos.resource.definitions.network.VXLANSpec"></a>

### VXLANSpec
VXLANSpec describes VXLAN settings if Kind == "vxlan".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  | ID is the VXLAN network identifier (VNI). |
| local | [common.NetIP](#common.NetIP) |  | Local is the source IP address (IPv4 or IPv6) of the tunnel endpoint. |
| group | [common.NetIP](#common.NetIP) |  | Group is the multicast group IP address (IPv4 or IPv6) of the tunnel. |
| port | [uint32](#uint32) |  | Port is the destination UDP port for VXLAN traffic. |
| learning | [bool](#bool) |  | Learning enables learning of source link addresses. |






<a name="talos.resource.definitions.network.VethSpec"></a>

### VethSpec
VethSpec identifies the expected peer of a veth endpoint.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| peer_name | [string](#string) |  |  |






<a name="talos.resource.definitions.network.WireguardPeer"></a>

### WireguardPeer
WireguardPeer describes a single peer.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| public_key | [string](#string) |  |  |
| preshared_key | [string](#string) |  | PresharedKey is used to configure the link, present only in the LinkSpec. |
| endpoint | [string](#string) |  |  |
| persistent_keepalive_interval | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| allowed_ips | [common.NetIPPrefix](#common.NetIPPrefix) | repeated |  |
| preshared_key_configured | [bool](#bool) |  | PresharedKeyConfigured is only used in LinkStatus to show whether the pre-shared key is set. |






<a name="talos.resource.definitions.network.WireguardSpec"></a>

### WireguardSpec
WireguardSpec describes Wireguard settings if Kind == "wireguard".


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| private_key | [string](#string) |  | PrivateKey is used to configure the link, present only in the LinkSpec. |
| public_key | [string](#string) |  | PublicKey is only used in LinkStatus to show the link status. |
| listen_port | [int64](#int64) |  |  |
| firewall_mark | [int64](#int64) |  |  |
| peers | [WireguardPeer](#talos.resource.definitions.network.WireguardPeer) | repeated |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/perf/perf.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/perf/perf.proto



<a name="talos.resource.definitions.perf.CPUSpec"></a>

### CPUSpec
CPUSpec represents the last CPU stats snapshot.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cpu | [CPUStat](#talos.resource.definitions.perf.CPUStat) | repeated |  |
| cpu_total | [CPUStat](#talos.resource.definitions.perf.CPUStat) |  |  |
| irq_total | [uint64](#uint64) |  |  |
| context_switches | [uint64](#uint64) |  |  |
| process_created | [uint64](#uint64) |  |  |
| process_running | [uint64](#uint64) |  |  |
| process_blocked | [uint64](#uint64) |  |  |
| soft_irq_total | [uint64](#uint64) |  |  |






<a name="talos.resource.definitions.perf.CPUStat"></a>

### CPUStat
CPUStat represents a single cpu stat.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| user | [double](#double) |  |  |
| nice | [double](#double) |  |  |
| system | [double](#double) |  |  |
| idle | [double](#double) |  |  |
| iowait | [double](#double) |  |  |
| irq | [double](#double) |  |  |
| soft_irq | [double](#double) |  |  |
| steal | [double](#double) |  |  |
| guest | [double](#double) |  |  |
| guest_nice | [double](#double) |  |  |






<a name="talos.resource.definitions.perf.MemorySpec"></a>

### MemorySpec
MemorySpec represents the last Memory stats snapshot.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mem_total | [uint64](#uint64) |  |  |
| mem_used | [uint64](#uint64) |  |  |
| mem_available | [uint64](#uint64) |  |  |
| buffers | [uint64](#uint64) |  |  |
| cached | [uint64](#uint64) |  |  |
| swap_cached | [uint64](#uint64) |  |  |
| active | [uint64](#uint64) |  |  |
| inactive | [uint64](#uint64) |  |  |
| active_anon | [uint64](#uint64) |  |  |
| inactive_anon | [uint64](#uint64) |  |  |
| active_file | [uint64](#uint64) |  |  |
| inactive_file | [uint64](#uint64) |  |  |
| unevictable | [uint64](#uint64) |  |  |
| mlocked | [uint64](#uint64) |  |  |
| swap_total | [uint64](#uint64) |  |  |
| swap_free | [uint64](#uint64) |  |  |
| dirty | [uint64](#uint64) |  |  |
| writeback | [uint64](#uint64) |  |  |
| anon_pages | [uint64](#uint64) |  |  |
| mapped | [uint64](#uint64) |  |  |
| shmem | [uint64](#uint64) |  |  |
| slab | [uint64](#uint64) |  |  |
| s_reclaimable | [uint64](#uint64) |  |  |
| s_unreclaim | [uint64](#uint64) |  |  |
| kernel_stack | [uint64](#uint64) |  |  |
| page_tables | [uint64](#uint64) |  |  |
| nf_sunstable | [uint64](#uint64) |  |  |
| bounce | [uint64](#uint64) |  |  |
| writeback_tmp | [uint64](#uint64) |  |  |
| commit_limit | [uint64](#uint64) |  |  |
| committed_as | [uint64](#uint64) |  |  |
| vmalloc_total | [uint64](#uint64) |  |  |
| vmalloc_used | [uint64](#uint64) |  |  |
| vmalloc_chunk | [uint64](#uint64) |  |  |
| hardware_corrupted | [uint64](#uint64) |  |  |
| anon_huge_pages | [uint64](#uint64) |  |  |
| shmem_huge_pages | [uint64](#uint64) |  |  |
| shmem_pmd_mapped | [uint64](#uint64) |  |  |
| cma_total | [uint64](#uint64) |  |  |
| cma_free | [uint64](#uint64) |  |  |
| huge_pages_total | [uint64](#uint64) |  |  |
| huge_pages_free | [uint64](#uint64) |  |  |
| huge_pages_rsvd | [uint64](#uint64) |  |  |
| huge_pages_surp | [uint64](#uint64) |  |  |
| hugepagesize | [uint64](#uint64) |  |  |
| direct_map4k | [uint64](#uint64) |  |  |
| direct_map2m | [uint64](#uint64) |  |  |
| direct_map1g | [uint64](#uint64) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/secrets/secrets.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/secrets/secrets.proto



<a name="talos.resource.definitions.secrets.APICertsSpec"></a>

### APICertsSpec
APICertsSpec describes etcd certs secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| server | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |
| skip_verifying_client_cert | [bool](#bool) |  | Skip verifying client certificate, to be used only with the maintenance mode operations. |






<a name="talos.resource.definitions.secrets.CertSANSpec"></a>

### CertSANSpec
CertSANSpec describes fields of the cert SANs.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| i_ps | [common.NetIP](#common.NetIP) | repeated |  |
| dns_names | [string](#string) | repeated |  |
| fqdn | [string](#string) |  |  |






<a name="talos.resource.definitions.secrets.EncryptionSaltSpec"></a>

### EncryptionSaltSpec
EncryptionSaltSpec describes the salt.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| disk_salt | [bytes](#bytes) |  |  |






<a name="talos.resource.definitions.secrets.EtcdCertsSpec"></a>

### EtcdCertsSpec
EtcdCertsSpec describes etcd certs secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| etcd | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| etcd_peer | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| etcd_admin | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| etcd_api_server | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |






<a name="talos.resource.definitions.secrets.EtcdRootSpec"></a>

### EtcdRootSpec
EtcdRootSpec describes etcd CA secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| etcd_ca | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  | EtcdCA is the issuing etcd CA. |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated | AcceptedCAs is the list of CA certificates trusted by etcd and etcd clients.<br><br>The issuing CA certificate is included in the list. |






<a name="talos.resource.definitions.secrets.KubeletSpec"></a>

### KubeletSpec
KubeletSpec describes root Kubernetes secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| endpoint | [common.URL](#common.URL) |  |  |
| bootstrap_token_id | [string](#string) |  |  |
| bootstrap_token_secret | [string](#string) |  |  |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |
| endpoint_tls_server_name | [string](#string) |  | EndpointTLSServerName, when non-empty, is propagated to the generated kubelet kubeconfig as `clusters[0].cluster.tls-server-name`, overriding the SNI/hostname the kubelet uses while still dialing Endpoint as the TCP destination. |






<a name="talos.resource.definitions.secrets.KubernetesCertsSpec"></a>

### KubernetesCertsSpec
KubernetesCertsSpec describes generated Kubernetes certificates.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| scheduler_kubeconfig | [string](#string) |  |  |
| controller_manager_kubeconfig | [string](#string) |  |  |
| localhost_admin_kubeconfig | [string](#string) |  | Admin-level kubeconfig with access through the localhost endpoint and cluster endpoints. |
| admin_kubeconfig | [string](#string) |  |  |






<a name="talos.resource.definitions.secrets.KubernetesDynamicCertsSpec"></a>

### KubernetesDynamicCertsSpec
KubernetesDynamicCertsSpec describes generated KubernetesCerts certificates.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| api_server | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| api_server_kubelet_client | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| front_proxy | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |






<a name="talos.resource.definitions.secrets.KubernetesRootSpec"></a>

### KubernetesRootSpec
KubernetesRootSpec describes root Kubernetes secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| endpoint | [common.URL](#common.URL) |  |  |
| local_endpoint | [common.URL](#common.URL) |  |  |
| cert_sa_ns | [string](#string) | repeated |  |
| dns_domain | [string](#string) |  |  |
| issuing_ca | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| service_account | [common.PEMEncodedKey](#common.PEMEncodedKey) |  | ServiceAccount is the issuing service account key. |
| aggregator_ca | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| aescbc_encryption_secret | [string](#string) |  |  |
| bootstrap_token_id | [string](#string) |  |  |
| bootstrap_token_secret | [string](#string) |  |  |
| secretbox_encryption_secret | [string](#string) |  |  |
| api_server_ips | [common.NetIP](#common.NetIP) | repeated |  |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |
| etcd_encryption_config | [google.protobuf.Struct](#google.protobuf.Struct) |  |  |
| accepted_aggregator_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |
| service_account_accepted_keys | [common.PEMEncodedKey](#common.PEMEncodedKey) | repeated | ServiceAccountAcceptedKeys are the accepted service account keys.<br><br>It already contains the public version of the issuing key. |
| issuer_url | [string](#string) |  | IssuerURL is the URL of the service account issuer. |
| accepted_issuers | [string](#string) | repeated | AcceptedIssuers are the accepted service account issuers.<br><br>It doesn't contain the issuerURL. |
| api_audiences | [string](#string) | repeated | APIAudiences are the accepted service account audiences. |






<a name="talos.resource.definitions.secrets.MaintenanceRootSpec"></a>

### MaintenanceRootSpec
MaintenanceRootSpec describes maintenance service CA.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ca | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |






<a name="talos.resource.definitions.secrets.OSRootSpec"></a>

### OSRootSpec
OSRootSpec describes operating system CA.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| issuing_ca | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| cert_sani_ps | [common.NetIP](#common.NetIP) | repeated |  |
| cert_sandns_names | [string](#string) | repeated |  |
| token | [string](#string) |  |  |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |
| trustd_check_ext_key_usage | [bool](#bool) |  | TrustdCheckExtKeyUsage enables strict verification of the trustd server certificate on worker nodes. |






<a name="talos.resource.definitions.secrets.TrustdCertsSpec"></a>

### TrustdCertsSpec
TrustdCertsSpec describes etcd certs secrets.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| server | [common.PEMEncodedCertificateAndKey](#common.PEMEncodedCertificateAndKey) |  |  |
| accepted_c_as | [common.PEMEncodedCertificate](#common.PEMEncodedCertificate) | repeated |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/security/security.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/security/security.proto



<a name="talos.resource.definitions.security.ImageKeylessVerifierSpec"></a>

### ImageKeylessVerifierSpec
ImageKeylessVerifierSpec represents a signature verification provider.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| issuer | [string](#string) |  | Issuer is the OIDC issuer URL. |
| subject | [string](#string) |  | Subject is the expected subject. |
| subject_regex | [string](#string) |  | SubjectRegex is a regex pattern for subject matching. |






<a name="talos.resource.definitions.security.ImagePublicKeyVerifierSpec"></a>

### ImagePublicKeyVerifierSpec
ImagePublicKeyVerifierSpec represents a signature verification provider with static public key.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| certificate | [string](#string) |  | Certificate is a public certificate in PEM format accepted for image signature verification. |






<a name="talos.resource.definitions.security.ImageVerificationRuleSpec"></a>

### ImageVerificationRuleSpec
ImageVerificationRuleSpec represents a verification rule.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| image_pattern | [string](#string) |  | ImagePattern is the image name pattern. |
| skip | [bool](#bool) |  | Skip is the action for matching images. |
| deny | [bool](#bool) |  | Deny is the action for matching images. |
| keyless_verifier | [ImageKeylessVerifierSpec](#talos.resource.definitions.security.ImageKeylessVerifierSpec) |  | KeylessVerifier is the keyless verifier configuration to use. |
| public_key_verifier | [ImagePublicKeyVerifierSpec](#talos.resource.definitions.security.ImagePublicKeyVerifierSpec) |  | PublicKeyVerifier is the public key verifier configuration to use. |






<a name="talos.resource.definitions.security.TUFTrustedRootSpec"></a>

### TUFTrustedRootSpec
TUFTrustedRootSpec represents a sigstore's TUF trusted root information.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| last_refresh_time | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  | LastRefreshTime is the last time the trusted root was refreshed. |
| json_data | [string](#string) |  | JSONData is the trusted root data in JSON format. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/siderolink/siderolink.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/siderolink/siderolink.proto



<a name="talos.resource.definitions.siderolink.ConfigSpec"></a>

### ConfigSpec
ConfigSpec describes Siderolink configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| api_endpoint | [string](#string) |  |  |
| host | [string](#string) |  |  |
| join_token | [string](#string) |  |  |
| insecure | [bool](#bool) |  |  |
| tunnel | [bool](#bool) |  |  |






<a name="talos.resource.definitions.siderolink.ProvisionStatusSpec"></a>

### ProvisionStatusSpec
ProvisionStatusSpec describes the result of the SideroLink provisioning.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| link_name | [string](#string) |  | LinkName is the name of the SideroLink interface. |
| node_address | [common.NetIPPrefix](#common.NetIPPrefix) |  | NodeAddress is the address of the node on the SideroLink interface. |
| grpc_tunnel | [bool](#bool) |  | GRPCTunnel is true if the Wireguard-over-GRPC tunnel is being used. |






<a name="talos.resource.definitions.siderolink.StatusSpec"></a>

### StatusSpec
StatusSpec describes Siderolink status.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| host | [string](#string) |  | Host is the Siderolink target host. |
| connected | [bool](#bool) |  | Connected is the status of the Siderolink GRPC connection. |
| link_name | [string](#string) |  | LinkName is the name of the interface used for the Siderolink tunnel. |
| grpc_tunnel | [bool](#bool) |  | GRPCTunnel is true if the Wireguard-over-GRPC tunnel is being used. |
| node_address | [common.NetIPPrefix](#common.NetIPPrefix) |  | NodeAddress is the address of the node on the SideroLink interface. |






<a name="talos.resource.definitions.siderolink.TunnelSpec"></a>

### TunnelSpec
TunnelSpec describes Siderolink GRPC Tunnel configuration.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| api_endpoint | [string](#string) |  | APIEndpoint is the Siderolink WireGuard over GRPC endpoint. |
| link_name | [string](#string) |  | LinkName is the name to use for WireGuard tunnel. |
| mtu | [int64](#int64) |  | MTU is the maximum transmission unit for the tunnel. |
| node_address | [common.NetIPPort](#common.NetIPPort) |  | NodeAddress is the virtual address of our node. It's used to identify our node in the WireGuard GRPC streamer. It's not the address of the actual WireGuard interface. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/storage/storage.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/storage/storage.proto



<a name="talos.resource.definitions.storage.LVMLogicalVolumeSpecSpec"></a>

### LVMLogicalVolumeSpecSpec
LVMLogicalVolumeSpecSpec is the spec for LVMLogicalVolumeSpec resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| vg_name | [string](#string) |  | VGName is the parent volume group name. |
| name | [string](#string) |  | Name is the logical volume name. |
| type | [talos.resource.definitions.enums.StorageLVMLogicalVolumeType](#talos.resource.definitions.enums.StorageLVMLogicalVolumeType) |  | Type is the LV layout. |
| size_bytes | [uint64](#uint64) |  | SizeBytes is the absolute LV size in bytes; used when SizePercentVG is zero. |
| size_percent_vg | [uint32](#uint32) |  | SizePercentVG, when non-zero, sizes the LV as a percentage of the VG. |
| mirrors | [uint32](#uint32) |  | Mirrors is the mirror count for raid1/raid10 layouts. |
| stripes | [uint32](#uint32) |  | Stripes is the stripe count for raid0/raid10 layouts; 0 means "all PVs", resolved by the reconcile controller. |






<a name="talos.resource.definitions.storage.LVMLogicalVolumeStatusSpec"></a>

### LVMLogicalVolumeStatusSpec
LVMLogicalVolumeStatusSpec mirrors selected `lvs` columns.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| path | [string](#string) |  | Path is the LV path (lv_path), e.g. /dev/vg0/data. Empty for hidden LVs. |
| dm_path | [string](#string) |  | DMPath is the device-mapper path (lv_dm_path), always populated when active. |
| name | [string](#string) |  | Name is the LV short name (lv_name). |
| full_name | [string](#string) |  | FullName is the qualified LV name (lv_full_name), e.g. "vg0/data". |
| vg_name | [string](#string) |  | VGName is the parent volume group name (vg_name). |
| uuid | [string](#string) |  | UUID is the stable LV identifier (lv_uuid). |
| layout | [string](#string) |  | Layout is the LV layout (lv_layout), e.g. "linear", "raid1", "thin,pool". |
| role | [string](#string) |  | Role is the LV role (lv_role), e.g. "public", "private,thin,pool,data". |
| permissions | [string](#string) |  | Permissions reflects lv_permissions. |
| allocation_policy | [string](#string) |  | AllocationPolicy reflects lv_allocation_policy. |
| allocation_locked | [string](#string) |  | AllocationLocked is the raw lv_allocation_locked column ("locked" / ""). |
| fixed_minor | [string](#string) |  | FixedMinor is the raw lv_fixed_minor column ("fixed" / ""). |
| active | [string](#string) |  | Active is the raw lv_active column ("active" / "" / "unknown"). |
| active_locally | [string](#string) |  | ActiveLocally is the raw lv_active_locally column ("active locally" / "" / "unknown"). |
| active_remotely | [string](#string) |  | ActiveRemotely is the raw lv_active_remotely column ("active remotely" / "" / "unknown"). |
| active_exclusively | [string](#string) |  | ActiveExclusively is the raw lv_active_exclusively column ("active exclusively" / "" / "unknown"). |
| suspended | [string](#string) |  | Suspended is the raw lv_suspended column ("suspended" / "" / "unknown"). |
| device_open | [string](#string) |  | DeviceOpen is the raw lv_device_open column ("open" / "" / "unknown"). |
| skip_activation | [string](#string) |  | SkipActivation is the raw lv_skip_activation column ("skip activation" / ""). |
| merging | [string](#string) |  | Merging is the raw lv_merging column ("merging" / ""). |
| converting | [string](#string) |  | Converting is the raw lv_converting column ("converting" / ""). |
| size | [string](#string) |  | Size is the raw lv_size column in bytes. |
| metadata_size | [string](#string) |  | MetadataSize is the raw lv_metadata_size column in bytes ("" when not applicable). |
| read_ahead | [string](#string) |  | ReadAhead is the raw lv_read_ahead column ("auto" or a byte count). |
| kernel_major | [string](#string) |  | KernelMajor is the raw lv_kernel_major column ("-1" when inactive, otherwise a number). |
| kernel_minor | [string](#string) |  | KernelMinor is the raw lv_kernel_minor column ("-1" when inactive, otherwise a number). |
| origin | [string](#string) |  | Origin is the LV name this LV is a snapshot/thin clone of (origin); empty otherwise. |
| origin_size | [string](#string) |  | OriginSize is the raw origin_size column in bytes ("" when not applicable). |
| pool_lv | [string](#string) |  | PoolLV is the parent thin/cache pool name (pool_lv); empty when not pool-backed. |
| data_lv | [string](#string) |  | DataLV is the data sub-LV name (data_lv); empty when not applicable. |
| metadata_lv | [string](#string) |  | MetadataLV is the metadata sub-LV name (metadata_lv); empty when not applicable. |
| move_pv | [string](#string) |  | MovePV is the source PV of an in-progress pvmove (move_pv); empty otherwise. |
| convert_lv | [string](#string) |  | ConvertLV is the target LV of an in-progress lvconvert (convert_lv); empty otherwise. |
| when_full | [string](#string) |  | WhenFull reflects lv_when_full ("error" / "queue" / ""). |
| tags | [string](#string) | repeated | Tags is the list of tags attached to the LV (lv_tags). |
| pretty_size | [string](#string) |  | PrettySize is the human-readable rendering of Size; empty when Size is not a byte count. |
| copy_percent | [string](#string) |  | CopyPercent is the raw copy_percent column: the sync progress of a raid or mirror LV ("0.00" to "100.00"); empty for other layouts. |
| health_status | [string](#string) |  | HealthStatus is the raw lv_health_status column ("partial" / "refresh needed" / "mismatches exist" / ""). |
| attr | [string](#string) |  | Attr is the raw lv_attr column. |
| raid_sync_action | [string](#string) |  | RaidSyncAction is the raw raid_sync_action column ("idle" / "frozen" / "resync" / "recover" / "check" / "repair" / ""); empty for non-raid LVs. |
| raid_mismatch_count | [string](#string) |  | RaidMismatchCount is the raw raid_mismatch_count column: mismatches found by the last check or repair; empty for non-raid LVs. |






<a name="talos.resource.definitions.storage.LVMPhysicalVolumeSpecSpec"></a>

### LVMPhysicalVolumeSpecSpec
LVMPhysicalVolumeSpecSpec is the spec for LVMPhysicalVolumeSpec resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  | Device is the block-device path to initialize as a PV. |
| vg_name | [string](#string) |  | VGName is the target volume group name. |






<a name="talos.resource.definitions.storage.LVMPhysicalVolumeStatusSpec"></a>

### LVMPhysicalVolumeStatusSpec
LVMPhysicalVolumeStatusSpec mirrors selected `pvs` columns.
Raw strings preserve LVM sentinel values.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  | Device is the block-device path backing the PV (pv_name). |
| vg_name | [string](#string) |  | VGName is the parent volume group name; empty if the PV is not in a VG. |
| uuid | [string](#string) |  | UUID is the stable PV identifier written to the PV label (pv_uuid). |
| format | [string](#string) |  | Format is the on-disk metadata format (pv_fmt), e.g. "lvm2". |
| allocatable | [string](#string) |  | Allocatable is the raw pv_allocatable column ("allocatable" / ""). |
| exported | [string](#string) |  | Exported is the raw pv_exported column ("exported" / ""). |
| missing | [string](#string) |  | Missing is the raw pv_missing column ("missing" / ""). |
| in_use | [string](#string) |  | InUse is the raw pv_in_use column ("used" / ""). |
| size | [string](#string) |  | Size is the raw pv_size column in bytes. |
| device_size | [string](#string) |  | DeviceSize is the raw dev_size column in bytes. |
| free | [string](#string) |  | Free is the raw pv_free column in bytes. |
| used | [string](#string) |  | Used is the raw pv_used column in bytes. |
| pe_count | [string](#string) |  | PECount is the raw pv_pe_count column. |
| pe_alloc_count | [string](#string) |  | PEAllocCount is the raw pv_pe_alloc_count column. |
| major | [string](#string) |  | Major is the raw pv_major column ("-1" for orphan PVs, otherwise the kernel major). |
| minor | [string](#string) |  | Minor is the raw pv_minor column ("-1" for orphan PVs, otherwise the kernel minor). |
| tags | [string](#string) | repeated | Tags is the list of tags attached to the PV (pv_tags). |
| pretty_size | [string](#string) |  | PrettySize is the human-readable rendering of Size. |
| pretty_device_size | [string](#string) |  | PrettyDeviceSize is the human-readable rendering of DeviceSize. |
| pretty_free | [string](#string) |  | PrettyFree is the human-readable rendering of Free. |






<a name="talos.resource.definitions.storage.LVMRefreshRequestSpec"></a>

### LVMRefreshRequestSpec
LVMRefreshRequestSpec is the spec for LVMRefreshRequest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| request | [int64](#int64) |  |  |






<a name="talos.resource.definitions.storage.LVMValidationErrorSpec"></a>

### LVMValidationErrorSpec
LVMValidationErrorSpec is the spec for LVMValidationError resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| vg_name | [string](#string) |  | VGName is the volume group the error relates to. |
| message | [string](#string) |  | Message describes the validation error. |






<a name="talos.resource.definitions.storage.LVMVolumeGroupSpecSpec"></a>

### LVMVolumeGroupSpecSpec
LVMVolumeGroupSpecSpec is the spec for LVMVolumeGroupSpec resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name is the volume group name. |
| physical_volumes | [string](#string) | repeated | PhysicalVolumes is the list of PV device paths. |






<a name="talos.resource.definitions.storage.LVMVolumeGroupStatusSpec"></a>

### LVMVolumeGroupStatusSpec
LVMVolumeGroupStatusSpec mirrors selected `vgs` columns.
Raw strings preserve LVM sentinel values.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  | Name is the volume group name (vg_name). |
| uuid | [string](#string) |  | UUID is the stable VG identifier (vg_uuid). |
| format | [string](#string) |  | Format is the on-disk metadata format (vg_fmt), e.g. "lvm2". |
| permissions | [string](#string) |  | Permissions reflects vg_permissions ("writeable" / "read-only" / "unknown" / ""). |
| extendable | [string](#string) |  | Extendable is the raw vg_extendable column ("extendable" / ""). |
| exported | [string](#string) |  | Exported is the raw vg_exported column ("exported" / ""). |
| partial | [string](#string) |  | Partial is the raw vg_partial column ("partial" / ""). |
| allocation_policy | [string](#string) |  | AllocationPolicy reflects vg_allocation_policy. |
| clustered | [string](#string) |  | Clustered is the raw vg_clustered column ("clustered" / ""). |
| shared | [string](#string) |  | Shared is the raw vg_shared column ("shared" / ""). |
| size | [string](#string) |  | Size is the raw vg_size column in bytes. |
| free | [string](#string) |  | Free is the raw vg_free column in bytes. |
| extent_size | [string](#string) |  | ExtentSize is the raw vg_extent_size column in bytes. |
| extent_count | [string](#string) |  | ExtentCount is the raw vg_extent_count column. |
| free_extent_count | [string](#string) |  | FreeExtentCount is the raw vg_free_count column. |
| max_lv | [string](#string) |  | MaxLV is the raw max_lv column; "0" means no limit. |
| max_pv | [string](#string) |  | MaxPV is the raw max_pv column; "0" means no limit. |
| lv_count | [string](#string) |  | LVCount is the raw lv_count column. |
| pv_count | [string](#string) |  | PVCount is the raw pv_count column. |
| snap_count | [string](#string) |  | SnapCount is the raw snap_count column. |
| missing_pv_count | [string](#string) |  | MissingPVCount is the raw vg_missing_pv_count column. |
| seq_no | [string](#string) |  | SeqNo is the raw vg_seqno column. |
| lock_type | [string](#string) |  | LockType is the raw vg_lock_type column. |
| system_id | [string](#string) |  | SystemID is the system_id stamped into VG metadata (vg_systemid). |
| tags | [string](#string) | repeated | Tags is the list of tags attached to the VG (vg_tags). |
| pretty_size | [string](#string) |  | PrettySize is the human-readable rendering of Size. |
| pretty_free | [string](#string) |  | PrettyFree is the human-readable rendering of Free. |






<a name="talos.resource.definitions.storage.MDArraySpecSpec"></a>

### MDArraySpecSpec
MDArraySpecSpec is the spec for MDArraySpec resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| level | [talos.resource.definitions.enums.StorageMDLevel](#talos.resource.definitions.enums.StorageMDLevel) |  | Level is the RAID level. |
| volume_selector | [google.api.expr.v1alpha1.CheckedExpr](#google.api.expr.v1alpha1.CheckedExpr) |  | VolumeSelector matches the member volumes of the array. |
| metadata | [talos.resource.definitions.enums.StorageMDMetadata](#talos.resource.definitions.enums.StorageMDMetadata) |  | Metadata is the on-disk MD metadata format. |






<a name="talos.resource.definitions.storage.MDArrayStatusSpec"></a>

### MDArrayStatusSpec
MDArrayStatusSpec is the spec for MDArrayStatus resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| level | [talos.resource.definitions.enums.StorageMDLevel](#talos.resource.definitions.enums.StorageMDLevel) |  | Level is the RAID level. |
| device | [string](#string) |  | Device is the stable by-id device path of the array. |
| members | [string](#string) | repeated | Members is the list of member device paths. |
| error | [string](#string) |  | Error is the last provisioning or health observation error, if any. |
| status | [talos.resource.definitions.enums.StorageMDArrayPhase](#talos.resource.definitions.enums.StorageMDArrayPhase) |  | Status is the provisioning/sync state of the array. |
| raid_devices | [int64](#int64) |  | RaidDevices is the observed active RAID device count. |
| uuid | [string](#string) |  | UUID is the stable MD array UUID. |
| name | [string](#string) |  | Name is the metadata-stamped array name. |
| metadata | [string](#string) |  | Metadata is the MD metadata format/version. |
| array_state | [string](#string) |  | ArrayState is the current sysfs array_state value. |
| sync_action | [string](#string) |  | SyncAction is the current sysfs sync_action value. |
| unmanaged | [bool](#bool) |  | Unmanaged is true when this array has no backing MDArraySpec.<br><br>Unmanaged arrays are reported for visibility only: they are discovered on disk (e.g. assembled by the kernel/udev before Talos ever wrote a RAIDArrayConfig for them), and are never reconciled or self-healed. |
| in_sync_members | [string](#string) | repeated | InSyncMembers is the list of members carrying current array data.<br><br>Members missing from it are faulty, spare, or still recovering. |






<a name="talos.resource.definitions.storage.MDRefreshRequestSpec"></a>

### MDRefreshRequestSpec
MDRefreshRequestSpec is the spec for MDRefreshRequest.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| request | [int64](#int64) |  |  |






<a name="talos.resource.definitions.storage.StoragePoolSpecSpec"></a>

### StoragePoolSpecSpec
StoragePoolSpecSpec identifies the backing volume; the resource ID identifies the pool.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  | VolumeID is the block volume ID of the backing volume, e.g. "u-vm-data".<br><br>It is the internal identifier the pool's mount is requested and tracked by; VolumeName is what the user configured. |
| volume_name | [string](#string) |  | VolumeName is the name of the user, existing or external volume backing the pool, e.g. "vm-data". |






<a name="talos.resource.definitions.storage.StoragePoolStatusSpec"></a>

### StoragePoolStatusSpec
StoragePoolStatusSpec reports the pool's backing volume, directory and observed attachability.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| volume_id | [string](#string) |  | VolumeID is the block volume ID of the backing volume, e.g. "u-vm-data".<br><br>It is the internal identifier consumers match the pool's backing by; VolumeName is what the user configured. |
| target_path | [string](#string) |  |  |
| phase | [talos.resource.definitions.enums.StorageStoragePoolPhase](#talos.resource.definitions.enums.StorageStoragePoolPhase) |  |  |
| error | [string](#string) |  |  |
| volume_name | [string](#string) |  | VolumeName is the name of the user, existing or external volume backing the pool, e.g. "vm-data".<br><br>It always names the same volume as VolumeID. |






<a name="talos.resource.definitions.storage.StoragePoolVolumeCopySpec"></a>

### StoragePoolVolumeCopySpec
StoragePoolVolumeCopySpec describes the initial source of a pool-owned copy.
Once published, a copy is adopted without consulting its source again.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| source | [string](#string) |  |  |
| digest | [string](#string) |  |  |
| source_library | [string](#string) |  | SourceLibrary is the immutable source dependency held until copy completion or withdrawal acknowledgment. |
| image | [bool](#bool) |  | Image imports a self-contained raw/qcow2 source into a writable disk. Format and Capacity describe the destination. False preserves immutable raw byte-copy media semantics, which require zero requested capacity. |






<a name="talos.resource.definitions.storage.StoragePoolVolumeCopyStatusSpec"></a>

### StoragePoolVolumeCopyStatusSpec
StoragePoolVolumeCopyStatusSpec observes initialization, never scheduler ownership.
Intent excludes writable capacity; growth does not initialize a disk again.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| phase | [talos.resource.definitions.enums.StorageStoragePoolVolumeCopyPhase](#talos.resource.definitions.enums.StorageStoragePoolVolumeCopyPhase) |  |  |
| intent | [string](#string) |  |  |






<a name="talos.resource.definitions.storage.StoragePoolVolumeSpecSpec"></a>

### StoragePoolVolumeSpecSpec
StoragePoolVolumeSpecSpec is the spec for StoragePoolVolumeSpec.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool | [string](#string) |  | Pool is the name of the storage pool the volume lives in. |
| name | [string](#string) |  | Name is the volume's name within that pool, which is its file name in the pool directory. |
| capacity | [uint64](#uint64) |  | Capacity is the logical size in bytes the volume is asked to have.<br><br>A volume is only ever grown towards it. One already larger is left alone: shrinking would truncate a filesystem its owner, not Talos, laid out. |
| format | [string](#string) |  | Format is the on-disk format the volume is created with, as libvirt names it.<br><br>It applies at creation only. A volume already in the pool under another format is refused rather than rewritten. |
| backing_file | [string](#string) |  | BackingFile is an optional base image path used only when creating the volume. An existing volume is not rebased when this changes. |
| backing_format | [string](#string) |  | BackingFormat is the format of BackingFile, independent of the overlay Format. If omitted, libvirt defaults the base to raw. It applies only at creation; existing volumes are not rebased. |
| copy | [StoragePoolVolumeCopySpec](#talos.resource.definitions.storage.StoragePoolVolumeCopySpec) |  | Copy requests an independent copy. A request without a source can adopt a completed pool-owned copy, but must never create an empty replacement. |






<a name="talos.resource.definitions.storage.StoragePoolVolumeStatusSpec"></a>

### StoragePoolVolumeStatusSpec
StoragePoolVolumeStatusSpec is the spec for StoragePoolVolumeStatus.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pool | [string](#string) |  | Pool is the name of the storage pool the volume lives in. |
| name | [string](#string) |  | Name is the volume's name within that pool. |
| path | [string](#string) |  | Path is the absolute host path of the volume's file.<br><br>Only meaningful when Ready. |
| format | [string](#string) |  | Format is the volume's actual on-disk format, as libvirt reports it.<br><br>Only meaningful when Ready. |
| capacity | [uint64](#uint64) |  | Capacity is the volume's actual logical size in bytes.<br><br>It may exceed the capacity asked for: a volume is never shrunk. |
| pending_capacity | [uint64](#uint64) |  | PendingCapacity is a growth which has been asked for but not applied yet, in bytes.<br><br>Zero when there is none. A volume a guest has open cannot be grown underneath it, so the change waits for the guest to stop rather than being lost or forced. |
| phase | [talos.resource.definitions.enums.StorageStoragePoolVolumePhase](#talos.resource.definitions.enums.StorageStoragePoolVolumePhase) |  | Phase reports whether the volume may be attached, independently of deferred growth or Error. |
| error | [string](#string) |  | Error describes why the volume is not ready, or -- when it is -- which part of what was asked for was refused. |
| copy | [StoragePoolVolumeCopyStatusSpec](#talos.resource.definitions.storage.StoragePoolVolumeCopyStatusSpec) |  | Copy observes the current copy intent; nil for blank volumes. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/time/time.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/time/time.proto



<a name="talos.resource.definitions.time.AdjtimeStatusSpec"></a>

### AdjtimeStatusSpec
AdjtimeStatusSpec describes Linux internal adjtime state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| offset | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| frequency_adjustment_ratio | [double](#double) |  |  |
| max_error | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| est_error | [google.protobuf.Duration](#google.protobuf.Duration) |  |  |
| status | [string](#string) |  |  |
| constant | [int64](#int64) |  |  |
| sync_status | [bool](#bool) |  |  |
| state | [string](#string) |  |  |






<a name="talos.resource.definitions.time.NTPStatusSpec"></a>

### NTPStatusSpec
NTPStatusSpec describes the state of the NTP client.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| spike_detected | [bool](#bool) |  | SpikeDetected indicates that the last time measurement was discarded by the spike filter.<br><br>A discarded measurement is not applied to the clock at all, so a filter which keeps rejecting looks exactly like a clock which is never corrected. |
| consecutive_spikes | [int64](#int64) |  | ConsecutiveSpikes is the number of time measurements discarded in a row by the spike filter. |






<a name="talos.resource.definitions.time.StatusSpec"></a>

### StatusSpec
StatusSpec describes time sync state.

This spec is used as a reconcile trigger by other controllers (most notably the
certificate generating ones in the `secrets` package), so it should only ever carry
fields which change rarely: anything which changes on every NTP poll belongs in
[NTPStatusSpec] instead.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| synced | [bool](#bool) |  | Synced indicates whether time is in sync. |
| epoch | [int64](#int64) |  | Epoch is incremented every time clock jumps more than 15min. |
| sync_disabled | [bool](#bool) |  | SyncDisabled indicates if time sync is disabled. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/definitions/v1alpha1/v1alpha1.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/definitions/v1alpha1/v1alpha1.proto



<a name="talos.resource.definitions.v1alpha1.ServiceSpec"></a>

### ServiceSpec
ServiceSpec describe service state.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| running | [bool](#bool) |  |  |
| healthy | [bool](#bool) |  |  |
| unknown | [bool](#bool) |  |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="resource/network/device_config.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## resource/network/device_config.proto



<a name="resource.network.DeviceConfigSpecSpec"></a>

### DeviceConfigSpecSpec
DeviceConfigSpecSpec is the spec for the network.DeviceConfigSpec resource.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| yaml_marshalled | [bytes](#bytes) |  | Contains YAML marshalled device config (as part of the machine config). |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->

 <!-- end services -->



<a name="security/security.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## security/security.proto



<a name="securityapi.CertificateRequest"></a>

### CertificateRequest
The request message containing the certificate signing request.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| csr | [bytes](#bytes) |  | Certificate Signing Request in PEM format. |






<a name="securityapi.CertificateResponse"></a>

### CertificateResponse
The response message containing signed certificate.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ca | [bytes](#bytes) |  | Certificate of the CA that signed the requested certificate in PEM format. |
| crt | [bytes](#bytes) |  | Signed X.509 requested certificate in PEM format. |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="securityapi.SecurityService"></a>

### SecurityService
The security service definition.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Certificate | [CertificateRequest](#securityapi.CertificateRequest) | [CertificateResponse](#securityapi.CertificateResponse) |  |

 <!-- end services -->



<a name="signer/signer.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## signer/signer.proto



<a name="signerapi.CertificateResponse"></a>

### CertificateResponse
CertificateResponse is returned by GetCertificate.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cert_pem | [bytes](#bytes) |  | PEM-encoded X.509 certificate. |






<a name="signerapi.PublicKeyResponse"></a>

### PublicKeyResponse
PublicKeyResponse is returned by GetPublicKey.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| pub_key_pem | [bytes](#bytes) |  | PEM-encoded SubjectPublicKeyInfo (PKIX). |






<a name="signerapi.SignRequest"></a>

### SignRequest
SignRequest is sent for the Sign RPC.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| digest | [bytes](#bytes) |  | Precomputed digest of the data to sign. Length must match `hash`. |
| hash | [Hash](#signerapi.Hash) |  | Hash algorithm used to produce `digest`. |
| scheme | [Scheme](#signerapi.Scheme) |  | Signature scheme the signer should produce. |






<a name="signerapi.SignResponse"></a>

### SignResponse
SignResponse is returned by the Sign RPC.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| signature | [bytes](#bytes) |  | Raw signature bytes, modulus-sized. |





 <!-- end messages -->


<a name="signerapi.Hash"></a>

### Hash
Hash identifies the digest algorithm used to produce SignRequest.digest.

| Name | Number | Description |
| ---- | ------ | ----------- |
| HASH_UNSPECIFIED | 0 |  |
| HASH_SHA256 | 1 |  |
| HASH_SHA384 | 2 |  |
| HASH_SHA512 | 3 |  |



<a name="signerapi.Scheme"></a>

### Scheme
Scheme identifies the signature algorithm the signer should produce.

| Name | Number | Description |
| ---- | ------ | ----------- |
| SCHEME_UNSPECIFIED | 0 |  |
| SCHEME_RSA_PKCS1V15 | 1 |  |
| SCHEME_RSA_PSS | 2 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="signerapi.SignerService"></a>

### SignerService
SignerService is implemented by an out-of-process SecureBoot/PCR signer.

The Talos imager opens a gRPC client connection to the signer's Unix
socket and calls these RPCs to fetch the signing certificate / public
key and to sign digests of the artifacts being built.

A YubiKey-based example implementation is available at:
https://github.com/jaakkonen/talos-secureboot

Conventions:
  - SecureBoot signing requires GetCertificate (the cert is embedded in
    the PE Authenticode signature so UEFI firmware can verify it). The
    public key is read from the certificate.
  - PCR signing requires GetPublicKey only (the public RSA key is
    embedded in the UKI's .pcrpkey section). GetCertificate is unused.
  - Sign always operates on a precomputed digest. The hash and scheme
    are declared in the request so the helper can route to the correct
    HSM primitive (RSA-PKCS1v15 / RSA-PSS).

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| GetCertificate | [.google.protobuf.Empty](#google.protobuf.Empty) | [CertificateResponse](#signerapi.CertificateResponse) | GetCertificate returns the X.509 certificate associated with the signing key, PEM-encoded. |
| GetPublicKey | [.google.protobuf.Empty](#google.protobuf.Empty) | [PublicKeyResponse](#signerapi.PublicKeyResponse) | GetPublicKey returns the public key associated with the signing key, PEM-encoded as a SubjectPublicKeyInfo (PKIX) block. |
| Sign | [SignRequest](#signerapi.SignRequest) | [SignResponse](#signerapi.SignResponse) | Sign produces a signature over the supplied digest. |

 <!-- end services -->



<a name="storage/storage.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## storage/storage.proto



<a name="storage.BlockDeviceWipe"></a>

### BlockDeviceWipe



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |






<a name="storage.BlockDeviceWipeDescriptor"></a>

### BlockDeviceWipeDescriptor
BlockDeviceWipeDescriptor represents a single block device to be wiped.

The device can be either a full disk (e.g. vda) or a partition (vda5).
The device should not be used in any of active volumes.
The device should not be used as a secondary (e.g. part of LVM).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [string](#string) |  | Device name to wipe (e.g. sda or sda5).<br><br>The name should be submitted without `/dev/` prefix. |
| method | [BlockDeviceWipeDescriptor.Method](#storage.BlockDeviceWipeDescriptor.Method) |  | Wipe method to use. |
| skip_volume_check | [bool](#bool) |  | Skip the volume in use check. |
| skip_secondary_check | [bool](#bool) |  | Skip the secondary disk check (e.g. underlying disk for RAID or LVM). |
| drop_partition | [bool](#bool) |  | Drop the partition (only applies if the device is a partition). |






<a name="storage.BlockDeviceWipeRequest"></a>

### BlockDeviceWipeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| devices | [BlockDeviceWipeDescriptor](#storage.BlockDeviceWipeDescriptor) | repeated |  |






<a name="storage.BlockDeviceWipeResponse"></a>

### BlockDeviceWipeResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [BlockDeviceWipe](#storage.BlockDeviceWipe) | repeated |  |






<a name="storage.Disk"></a>

### Disk
Disk represents a disk.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| size | [uint64](#uint64) |  | Size indicates the disk size in bytes. |
| model | [string](#string) |  | Model idicates the disk model. |
| device_name | [string](#string) |  | DeviceName indicates the disk name (e.g. `sda`). |
| name | [string](#string) |  | Name as in `/sys/block/<dev>/device/name`. |
| serial | [string](#string) |  | Serial as in `/sys/block/<dev>/device/serial`. |
| modalias | [string](#string) |  | Modalias as in `/sys/block/<dev>/device/modalias`. |
| uuid | [string](#string) |  | Uuid as in `/sys/block/<dev>/device/uuid`. |
| wwid | [string](#string) |  | Wwid as in `/sys/block/<dev>/device/wwid`. |
| type | [Disk.DiskType](#storage.Disk.DiskType) |  | Type is a type of the disk: nvme, ssd, hdd, sd card. |
| bus_path | [string](#string) |  | BusPath is the bus path of the disk. |
| system_disk | [bool](#bool) |  | SystemDisk indicates that the disk is used as Talos system disk. |
| subsystem | [string](#string) |  | Subsystem is the symlink path in the `/sys/block/<dev>/subsystem`. |
| readonly | [bool](#bool) |  | Readonly specifies if the disk is read only. |






<a name="storage.Disks"></a>

### Disks
DisksResponse represents the response of the `Disks` RPC.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| disks | [Disk](#storage.Disk) | repeated |  |






<a name="storage.DisksResponse"></a>

### DisksResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Disks](#storage.Disks) | repeated |  |





 <!-- end messages -->


<a name="storage.BlockDeviceWipeDescriptor.Method"></a>

### BlockDeviceWipeDescriptor.Method


| Name | Number | Description |
| ---- | ------ | ----------- |
| FAST | 0 | Fast wipe - wipe only filesystem signatures. |
| ZEROES | 1 | Zeroes wipe - wipe by overwriting with zeroes (might be slow depending on the disk size and available hardware features). |



<a name="storage.Disk.DiskType"></a>

### Disk.DiskType


| Name | Number | Description |
| ---- | ------ | ----------- |
| UNKNOWN | 0 |  |
| SSD | 1 |  |
| HDD | 2 |  |
| NVME | 3 |  |
| SD | 4 |  |
| CD | 5 |  |


 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="storage.StorageService"></a>

### StorageService
StorageService represents the storage service.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Disks | [.google.protobuf.Empty](#google.protobuf.Empty) | [DisksResponse](#storage.DisksResponse) |  |
| BlockDeviceWipe | [BlockDeviceWipeRequest](#storage.BlockDeviceWipeRequest) | [BlockDeviceWipeResponse](#storage.BlockDeviceWipeResponse) | BlockDeviceWipe performs a wipe of the blockdevice (partition or disk).<br><br>The method doesn't require a reboot, and it can only wipe blockdevices which are not being used as volumes at the moment. Wiping of volumes requires a different API. |

 <!-- end services -->



<a name="time/time.proto"></a>
<p align="right"><a href="#top">Top</a></p>

## time/time.proto



<a name="time.Time"></a>

### Time



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| metadata | [common.Metadata](#common.Metadata) |  |  |
| server | [string](#string) |  |  |
| localtime | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |
| remotetime | [google.protobuf.Timestamp](#google.protobuf.Timestamp) |  |  |






<a name="time.TimeRequest"></a>

### TimeRequest
The response message containing the ntp server


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| server | [string](#string) |  |  |






<a name="time.TimeResponse"></a>

### TimeResponse
The response message containing the ntp server, time, and offset


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| messages | [Time](#time.Time) | repeated |  |





 <!-- end messages -->

 <!-- end enums -->

 <!-- end HasExtensions -->


<a name="time.TimeService"></a>

### TimeService
The time service definition.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Time | [.google.protobuf.Empty](#google.protobuf.Empty) | [TimeResponse](#time.TimeResponse) |  |
| TimeCheck | [TimeRequest](#time.TimeRequest) | [TimeResponse](#time.TimeResponse) |  |

 <!-- end services -->



## Scalar Value Types

| .proto Type | Notes | C++ | Java | Python | Go | C# | PHP | Ruby |
| ----------- | ----- | --- | ---- | ------ | -- | -- | --- | ---- |
| <a name="double" /> double |  | double | double | float | float64 | double | float | Float |
| <a name="float" /> float |  | float | float | float | float32 | float | float | Float |
| <a name="int32" /> int32 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint32 instead. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="int64" /> int64 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint64 instead. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="uint32" /> uint32 | Uses variable-length encoding. | uint32 | int | int/long | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="uint64" /> uint64 | Uses variable-length encoding. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum or Fixnum (as required) |
| <a name="sint32" /> sint32 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int32s. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sint64" /> sint64 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int64s. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="fixed32" /> fixed32 | Always four bytes. More efficient than uint32 if values are often greater than 2^28. | uint32 | int | int | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="fixed64" /> fixed64 | Always eight bytes. More efficient than uint64 if values are often greater than 2^56. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum |
| <a name="sfixed32" /> sfixed32 | Always four bytes. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sfixed64" /> sfixed64 | Always eight bytes. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="bool" /> bool |  | bool | boolean | boolean | bool | bool | boolean | TrueClass/FalseClass |
| <a name="string" /> string | A string must always contain UTF-8 encoded or 7-bit ASCII text. | string | String | str/unicode | string | string | string | String (UTF-8) |
| <a name="bytes" /> bytes | May contain any arbitrary sequence of bytes. | string | ByteString | str | []byte | ByteString | string | String (ASCII-8BIT) |

