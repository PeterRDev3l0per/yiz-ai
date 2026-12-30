package opencoderuntimeplugins

// releasedPluginDigests maps each managed OpenCode plugin name to the SHA-256
// of every byte sequence this program has installed for it. It is the ownership
// proof for those files: when an asset changes, add the new digest and keep the
// earlier ones.
var releasedPluginDigests = map[string][]string{
	"model-variants.ts": {
		"eba140aeca9465fa64464c829b308c5e4b1ae062bc846f6aebf22f9104be7ee3", // plugins/
		"a1dd4d2b57a711696a950c4778dee744de048e62e5e2fd4b12ad0d4c78caab6d", // plugins-v2/
	},
	"skill-registry.ts": {
		"418b0a59a5e33c0bd8ca685c84f29be3bc17b4be447239a520682593da3225d7", // plugins/
		"302e90e639f1afee027a1a785b9b7fc7643081dac5dbed43337047c1a3eecfe1", // plugins-v2/
	},
}
