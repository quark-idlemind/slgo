package sl

// The region flags a program is likely to ask about, numbered as the
// viewer numbers them (llregionflags.h).  They are in Region.Extended
// and RegionDetails.Extended.
const (
	RegionAllowDamage         uint64 = 1 << 0
	RegionBlockTerraform      uint64 = 1 << 6
	RegionBlockLandResell     uint64 = 1 << 7
	RegionSandbox             uint64 = 1 << 8
	RegionSkipCollisions      uint64 = 1 << 12
	RegionSkipScripts         uint64 = 1 << 13
	RegionSkipPhysics         uint64 = 1 << 14
	RegionBlockFly            uint64 = 1 << 19
	RegionAllowDirectTeleport uint64 = 1 << 20
	RegionEstateSkipScripts   uint64 = 1 << 21
	RegionRestrictPush        uint64 = 1 << 22
	RegionAllowVoice          uint64 = 1 << 28
	RegionDenyBots            uint64 = 1 << 31
)
