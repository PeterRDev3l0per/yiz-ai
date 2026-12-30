package opencoderuntimeplugins

// releasedPluginDigests maps each managed OpenCode plugin name to the SHA-256
// of every byte sequence this program has installed for it. It is the ownership
// proof for those files: when an asset changes, add the new digest and keep the
// earlier ones.
var releasedPluginDigests = map[string][]string{
	"model-variants.ts": {
		"47bad2b6a0ebc13cb921174b8b2d61628767b312edd2373a426b6979e5df170d", // plugins/
		"6c894d141b97b67f2689b41afc79579ce3be2f3aa57aa2de9586645fbf0b18f4", // plugins-v2/
	},
	"skill-registry.ts": {
		"1164d2b0221e31e9ad1fdb6b88d1ae0fcd7071bd872fc17c49aa9b18d6d0551d", // plugins/
		"edee3cede7b8f1a847e1e52fc11e82d0a89d36e84248aefc0329f1cabaf616d3", // plugins-v2/
	},
}
