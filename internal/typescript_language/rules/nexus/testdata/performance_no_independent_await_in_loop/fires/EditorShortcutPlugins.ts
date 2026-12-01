// A text editor gathers keyboard shortcuts from its plugins at startup. Each loader imports one
// plugin and reads its shortcut table, so no load depends on another. The Object.assign into the
// shared table cares about order only when two plugins bind the same key, and assigning the
// Promise.all results one after another in the same order keeps exactly that precedence.
// Expected: 1 finding.
interface EditorShortcutInterface {
    description: string;
}
type PluginShortcutLoaderType = () => Promise<Record<string, EditorShortcutInterface>>;
declare const pluginShortcutLoaders: Array<[string, PluginShortcutLoaderType]>;
declare function loadPluginShortcuts(
    pluginName: string,
    load: PluginShortcutLoaderType,
): Promise<Record<string, EditorShortcutInterface>>;

export async function composeShortcuts(): Promise<Record<string, EditorShortcutInterface>> {
    const composedShortcuts: Record<string, EditorShortcutInterface> = {};
    for(const [pluginName, load] of pluginShortcutLoaders) {
        Object.assign(composedShortcuts, await loadPluginShortcuts(pluginName, load));
    }
    return composedShortcuts;
}
