/* eslint-disable */

/// <reference lib="es2018" />
/// <reference lib="dom" />
/// <reference lib="esnext.disposable" />
export type Result<T> = (
  | {
      /** Whether the call succeeded. */
      readonly ok: true;
      /** The value the call produced. */
      readonly value: T;
    }
  | {
      /** Whether the call succeeded. */
      readonly ok: false;
      /** Why the call failed. */
      readonly error: Error;
    }
) & {
  /** Returns the value, throwing the error if the call failed. */
  unwrap(): T;
  /** Returns the value, or the fallback if the call failed. */
  unwrapOr(fallback: T): T;
};
export declare namespace calculator2 {
  interface BuySimilarDefence {
    readonly Label: string;
    readonly TradeKey: string;
    readonly Value: number;
  }
  interface BuySimilarDefenceFilter {
    readonly Min?: number;
    readonly Max?: number;
    readonly Checked: boolean;
  }
  interface BuySimilarModFilter {
    readonly Min?: number;
    readonly Max?: number;
    readonly Checked: boolean;
  }
  interface BuySimilarOptions {
    readonly League: string;
    readonly Listed: number;
    readonly BaseType: boolean;
    readonly IlvlMin?: number;
    readonly IlvlMax?: number;
    readonly Defences?: Array<calculator2.BuySimilarDefenceFilter>;
    readonly Mods?: Array<calculator2.BuySimilarModFilter>;
  }
  interface CalcsInputs {
    readonly SkillNumber: number;
    readonly BuffMode: string;
    readonly ShowMinion: boolean;
  }
  interface CompareModRow {
    readonly Key: string;
    readonly Value: number;
    readonly Display: string;
    readonly SourceType: string;
    readonly SourceName: string;
    readonly ModName: string;
  }
  interface ComparePowerBuilder {
    Progress(): number;
    Report(): (Array<calculator2.ComparePowerEntry> | undefined);
    StepMs(budgetMs: number): number;
    /** Releases the Go resources behind this wrapper. */
    release(): void;
    [Symbol.dispose](): void;
  }
  interface ComparePowerCategories {
    readonly TreeNodes: boolean;
    readonly Items: boolean;
    readonly SkillGems: boolean;
    readonly SupportGems: boolean;
    readonly Config: boolean;
  }
  interface ComparePowerEntry {
    readonly Category: string;
    readonly Name: string;
    readonly NodeID: number;
    readonly SlotName: string;
    readonly Var: string;
    readonly Rarity: string;
    readonly PathDist: number;
    readonly Impact?: Array<number>;
  }
  interface CompareSkillBreakdownRow {
    readonly Value: string;
    readonly Name: string;
    readonly Source: string;
    readonly SourceName: string;
  }
  interface ConfigRelevance {
    readonly Conds?: Array<string>;
    readonly MinionConds?: Array<string>;
    readonly EnemyConds?: Array<string>;
    readonly Mults?: Array<string>;
    readonly EnemyMults?: Array<string>;
    readonly Stats?: Array<string>;
    readonly EnemyStats?: Array<string>;
    readonly TagTypes?: Array<string>;
    readonly Flags?: Array<string>;
    readonly PlayerFlags?: Array<string>;
    readonly MinionFlags?: Array<string>;
    readonly Mods?: Array<string>;
    readonly Skills?: Array<string>;
    readonly TransfiguredSkills?: Array<string>;
    readonly SkillTypes?: Array<string>;
    readonly SkillFlags?: Array<string>;
    readonly SkillData?: Array<string>;
    readonly GemFamilies?: Array<string>;
  }
  interface ConfigSetView {
    readonly ID: number;
    readonly Title: string;
  }
  interface ConfigValue {
    readonly Number: number;
    readonly String: string;
    readonly Boolean: boolean;
    readonly IsNumber: boolean;
    readonly IsString: boolean;
    readonly IsBoolean: boolean;
  }
  interface GemListEntry {
    readonly ID: string;
    readonly Name: string;
    readonly Tags?: Array<string>;
    readonly Support: boolean;
    readonly IsLineage: boolean;
    readonly Legacy: boolean;
    readonly LevelRequirement: number;
    readonly Color: number;
  }
  interface GemOptions {
    readonly DefaultGemLevel: string;
    readonly DefaultGemQuality: number;
    readonly ShowSupportGemTypes: string;
    readonly ShowLegacyGems: boolean;
    readonly SortGemsByDPS: boolean;
    readonly SortGemsByDPSField: string;
  }
  interface ItemDBFilter {
    readonly Slot: number;
    readonly Type: number;
    readonly League: number;
    readonly Requirement: number;
    readonly Obtainable: number;
    readonly Search: string;
    readonly SearchMode: number;
  }
  interface ModSectionData {
    readonly ModName?: Array<string>;
    readonly Multi: boolean;
    readonly ModType: string;
    readonly Cfg: string;
    readonly ModSource: string;
    readonly Enemy: boolean;
    readonly Actor: string;
  }
  interface ModSectionRow {
    readonly Value: string;
    readonly Name: string;
    readonly Flags: string;
    readonly Tags: string;
    readonly Source: string;
    readonly SourceName: string;
    readonly Totals?: Array<string>;
    readonly ItemID: number;
    readonly NodeID: number;
  }
  interface PartySummaryEntry {
    readonly Group: string;
    readonly Name: string;
    readonly Value: string;
  }
  interface PlayerProgress {
    readonly Level: number;
    readonly Act: string;
    readonly Extra: number;
    readonly NormalPassives: number;
    readonly UsedMax: number;
    readonly WeaponSet1Used: number;
    readonly WeaponSet2Used: number;
    readonly WeaponSet3Used: number;
    readonly WeaponSetCount: number;
    readonly WeaponSetMax: number;
    readonly AscUsed: number;
    readonly AscMax: number;
    readonly Warnings?: Array<string>;
  }
  interface PowerReportRow {
    readonly ID: number;
    readonly Name: string;
    readonly Type: string;
    readonly Allocated: boolean;
    readonly Power: number;
    readonly PathPower: number;
    readonly PathDist: number;
    readonly PathPending: boolean;
  }
  interface SkillDPS {
    readonly Name: string;
    readonly DPS: number;
    readonly Count: number;
    readonly Trigger: string;
    readonly SkillPart: string;
    readonly Source: string;
  }
  interface SkillSelectControls {
    readonly Skills?: Array<string>;
    readonly StatSets?: Array<string>;
    readonly StageCount: string;
    readonly MineCount: string;
    readonly MainActiveSkill: number;
    readonly StatSet: number;
    readonly SkillShown: boolean;
    readonly SkillEnabled: boolean;
    readonly StatSetShown: boolean;
    readonly StatSetEnabled: boolean;
    readonly PartShown: boolean;
    readonly StageShown: boolean;
    readonly MineShown: boolean;
    readonly Minions?: Array<string>;
    readonly MinionSkills?: Array<string>;
    readonly MinionSkillStatSets?: Array<string>;
    readonly Minion: number;
    readonly MinionSkill: number;
    readonly MinionSkillStatSet: number;
    readonly MinionShown: boolean;
    readonly MinionEnabled: boolean;
    readonly MinionLibraryShown: boolean;
    readonly BeastLibraryShown: boolean;
    readonly MinionSkillShown: boolean;
    readonly MinionSkillEnabled: boolean;
    readonly MinionSkillStatSetShown: boolean;
    readonly MinionSkillStatSetEnabled: boolean;
  }
  interface SkillSetView {
    readonly ID: number;
    readonly Title: string;
  }
  interface SocketGroupView {
    readonly Label: string;
    readonly Skills?: Array<string>;
  }
}
export declare namespace config {
  function InitLogging(withTime: boolean): void;
}
export declare namespace exposition {
  interface AffixControlView {
    readonly Type: string;
    readonly List?: Array<exposition.AffixEntryView>;
    readonly SelIndex: number;
    readonly SliderShown: boolean;
    readonly SliderVal: number;
  }
  interface AffixEntryView {
    readonly Label: string;
    readonly ModList?: Array<string>;
    readonly HaveRange: boolean;
    readonly Tooltip?: Array<string>;
  }
  interface BuildPlannerExportAll {
    Files?: Array<exposition.BuildPlannerFile>;
    Errors?: Array<string>;
    /** Releases the Go resources behind this wrapper. */
    release(): void;
    [Symbol.dispose](): void;
  }
  interface BuildPlannerFile {
    readonly FileName: string;
    readonly JSON: string;
  }
  interface BuildPlannerLoadout {
    Name: string;
    FileName: string;
    SpecIndex: number;
    SkillSetID: number;
    ItemSetID: number;
    /** Releases the Go resources behind this wrapper. */
    release(): void;
    [Symbol.dispose](): void;
  }
  interface BuildPlannerMeta {
    readonly Name: string;
    readonly Author: string;
    readonly Description: string;
    readonly UseGeneratedItemText: boolean;
  }
  interface BuildPlannerSet {
    readonly Label: string;
    readonly Key: number;
  }
  interface BuildPlannerSets {
    readonly Trees?: Array<exposition.BuildPlannerSet>;
    readonly SkillSets?: Array<exposition.BuildPlannerSet>;
    readonly ItemSets?: Array<exposition.BuildPlannerSet>;
  }
  interface BuySimilarMod {
    readonly Type: string;
    readonly Min: string;
    readonly Lines?: Array<string>;
    readonly CanSearch: boolean;
    readonly HasBoxes: boolean;
  }
  interface BuySimilarView {
    readonly Name: string;
    readonly BaseName: string;
    readonly Category: string;
    readonly Defences?: Array<calculator2.BuySimilarDefence>;
    readonly Mods?: Array<exposition.BuySimilarMod>;
    readonly Listed?: Array<string>;
    readonly Unique: boolean;
  }
  interface CalcsBreakdown {
    readonly Lines?: Array<string>;
    readonly Radius: number;
    readonly Tables?: Array<exposition.CalcsBreakdownTable>;
    readonly Gear: boolean;
    readonly GearTable: exposition.CalcsBreakdownTable;
  }
  interface CalcsBreakdownCol {
    readonly Label: string;
    readonly Key: string;
  }
  interface CalcsBreakdownTable {
    readonly Label: string;
    readonly Footer: string;
    readonly Columns?: Array<exposition.CalcsBreakdownCol>;
    readonly Rows?: Array<Record<string, string> | undefined>;
  }
  interface CalcsModEntry {
    readonly Cfg: string;
    readonly ModSource: string;
    readonly Enemy: boolean;
    readonly ModName?: Array<string>;
    readonly ModType: string;
    readonly Actor: string;
  }
  interface CalcsModQuery {
    readonly Entries?: Record<string, Readonly<exposition.CalcsModEntry>>;
  }
  interface CalcsOutputs {
    readonly Output?: Record<string, number>;
    readonly Flags?: Record<string, boolean>;
    readonly Strings?: Record<string, string>;
    readonly MainHand?: Record<string, number>;
    readonly OffHand?: Record<string, number>;
    readonly SkillFlags?: Record<string, boolean>;
    readonly SkillData?: Record<string, boolean>;
    readonly Inputs: calculator2.CalcsInputs;
    readonly Controls: calculator2.SkillSelectControls;
    readonly HaveMinion: boolean;
  }
  interface Calculator {
    AddDBItem(kind: string, name: string, equip: boolean, second: boolean): Result<number>;
    AddDisplayItem(slot: string): Result<number>;
    AddGem(group: number, gemID: string): Result<void>;
    AddPartyMember(xmlText: string, destination: string, appendMode: boolean): Result<void>;
    AddSkillsUndoState(): void;
    AllocateAttributeNode(id: number, attributeIndex: number, allocMode: number): Result<void>;
    BuildItemCompare(id: number): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    BuildPlannerExport(meta: exposition.BuildPlannerMeta, specIndex: number, skillSetID: number, itemSetID: number): Result<exposition.BuildPlannerFile>;
    BuildPlannerExportAll(meta: exposition.BuildPlannerMeta, specIndex: number): Result<exposition.BuildPlannerExportAll>;
    BuildPlannerLoadouts(): (Array<exposition.BuildPlannerLoadout> | undefined);
    BuildPlannerSets(): exposition.BuildPlannerSets;
    BuySimilar(slotName: string): Promise<Result<(exposition.BuySimilarView | undefined)>>;
    BuySimilarURL(slotName: string, o: calculator2.BuySimilarOptions): Promise<Result<string>>;
    CalcsBreakdownModList(name: string, minion: boolean): Result<(Array<calculator2.ModSectionRow> | undefined)>;
    CalcsBreakdowns(): Result<(Record<string, Readonly<exposition.CalcsBreakdown>> | undefined)>;
    CalcsCompareModRows(sd: calculator2.ModSectionData): Result<(Array<calculator2.CompareModRow> | undefined)>;
    CalcsInputs(): Result<calculator2.CalcsInputs>;
    CalcsModSection(sd: calculator2.ModSectionData): Result<(Array<calculator2.ModSectionRow> | undefined)>;
    CalcsMods(query: exposition.CalcsModQuery): Result<(Record<string, number> | undefined)>;
    CalcsOutputs(): Result<(exposition.CalcsOutputs | undefined)>;
    CalcsSectionCollapsed(id: string, subsection: string): [boolean, boolean];
    Calculate(): Promise<Result<(exposition.Outputs | undefined)>>;
    ChangeTreeAscendancy(ascendClassID: number): Result<void>;
    ChangeTreeClass(classID: number, choice: number): Result<boolean>;
    ClearParty(destination: string): void;
    ClickNode(id: number, right: boolean, hotkey: number, confirmClassChange: boolean, allocMode: number, trace: Array<number> | undefined): Result<number>;
    ClickNodeConnectPath(id: number, hotkey: number, allocMode: number): Result<number>;
    CloseDisplayItem(): Result<void>;
    CompareEquipItem(from: exposition.Calculator | undefined, slotName: string): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    CompareItemCards(from: exposition.Calculator | undefined, slotName: string): Result<(exposition.CompareItemCardsView | undefined)>;
    CompareItems(from: exposition.Calculator | undefined): Result<(exposition.CompareItemsView | undefined)>;
    CompareModsEqual(from: exposition.Calculator | undefined, sds: Array<calculator2.ModSectionData> | undefined): Result<(Array<boolean> | undefined)>;
    CompareSkillBreakdown(name: string): Result<(Array<calculator2.CompareSkillBreakdownRow> | undefined)>;
    ConfigCompare(name: string, value: calculator2.ConfigValue): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    ConfigPlaceholders(): (Record<string, number> | undefined);
    ConfigRelevance(query: calculator2.ConfigRelevance): Result<calculator2.ConfigRelevance>;
    ConfigSets(): exposition.ConfigSetsView;
    ConvertAllTreeSpecs(version: string): Result<string>;
    ConvertTreeSpec(version: string, remove: boolean): Result<string>;
    CopyCompareItem(from: exposition.Calculator | undefined, slotName: string, andUse: boolean): Result<boolean>;
    CopyCompareSpec(from: exposition.Calculator | undefined, andUse: boolean): Result<void>;
    CopyConfigSet(id: number, title: string): number;
    CopyItemSet(id: number, title: string): Result<void>;
    CopySkillSet(id: number, title: string): Result<number>;
    CopySocketGroup(index: number): Result<string>;
    CopyTreeSpec(specID: number, title: string): Result<void>;
    CraftDisplayItem(rarity: number, title: string, base: string): Result<void>;
    CraftItemCompare(rarity: number, title: string, base: string): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    CustomModGroupCompare(i: number): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    CustomModifierBlocks(): (Array<exposition.CustomBlock> | undefined);
    DBItemCompare(kind: string, name: string): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    DeleteAllSocketGroups(): Result<void>;
    DeleteConfigSet(id: number): void;
    DeleteItem(id: number): Result<void>;
    DeleteItemSet(id: number): Result<void>;
    DeleteSkillSet(id: number): Result<void>;
    DeleteSocketGroup(index: number): Result<void>;
    DeleteTreeSpec(specID: number): void;
    DisablePartyEffects(): void;
    DisplayItemAffixRoll(control: number, val: number): Result<(Array<string> | undefined)>;
    DisplayItemAffixes(): Result<(Array<exposition.AffixControlView> | undefined)>;
    DisplayItemCompare(): Promise<Result<(exposition.ItemCompareView | undefined)>>;
    DisplayItemRanges(): Result<[(Array<exposition.RangeLineView> | undefined), number]>;
    EditDisplayItemText(text: string, rarity: string): Result<void>;
    EditItem(id: number): Result<void>;
    EquippedItems(): Result<(exposition.ItemsView | undefined)>;
    ExportCode(player: Array<exposition.SavedStat> | undefined, fullDPS: Array<exposition.SavedFullDPS> | undefined, minion: Array<exposition.SavedStat> | undefined): Result<string>;
    ExportParty(): boolean;
    ExportTreeLink(): Result<string>;
    GemOptions(): calculator2.GemOptions;
    GemSortCache(group: number, gemIDs: Array<string> | undefined): Result<(exposition.GemSortCacheView | undefined)>;
    GemSortDPS(group: number, gemIDs: Array<string> | undefined, field: string): Promise<Result<(exposition.GemSortDPSView | undefined)>>;
    HoverNode(id: number, allocMode: number): exposition.TreeHover;
    ImportParty(xmlText: string, destination: string, appendMode: boolean): Result<void>;
    ImportTreeLink(title: string, treeLink: string): Result<string>;
    ItemDBRows(kind: string, f: calculator2.ItemDBFilter): Result<(Array<exposition.ItemDBRow> | undefined)>;
    ItemText(id: number): Result<string>;
    ItemsPage(): Result<(exposition.ItemsPageView | undefined)>;
    MoveConfigSet(from: number, to: number): void;
    MoveItemSet(from: number, to: number): Result<void>;
    MoveSocketGroup(from: number, to: number): Result<void>;
    MoveTreeSpec(from: number, to: number): void;
    NewComparePowerBuilder(from: exposition.Calculator | undefined, stats: Array<string> | undefined, categories: calculator2.ComparePowerCategories): Result<(calculator2.ComparePowerBuilder | undefined)>;
    NewConfigSet(title: string): number;
    NewItemSet(title: string): Result<void>;
    NewSkillSet(title: string): Result<number>;
    NewSocketGroup(): Result<number>;
    NewTreeSpec(title: string): Result<void>;
    NodeCompare(id: number, trace: Array<number> | undefined, tracing: boolean): Promise<Result<(exposition.NodeCompareView | undefined)>>;
    NodePower(): Result<(exposition.NodePowerView | undefined)>;
    NodePowerReport(): Result<(Array<calculator2.PowerReportRow> | undefined)>;
    NodeTip(id: number, trace: Array<number> | undefined, tracing: boolean): Result<(exposition.NodeTipView | undefined)>;
    Notes(): string;
    OpenDBItem(kind: string, name: string): Result<void>;
    OpenItemText(raw: string, normalise: boolean): Result<void>;
    PartyBuffers(): (Record<string, string> | undefined);
    PartyEffectsApplied(): boolean;
    PartyEffectsDisabled(): boolean;
    PartyExports(): (Record<string, string> | undefined);
    PartyImpact(stats: Array<string> | undefined): Promise<Result<(Array<exposition.PartyImpactRow> | undefined)>>;
    PartyMembers(): (Array<exposition.PartyMember> | undefined);
    PartyOptions(): [string, boolean, boolean];
    PartySummaries(): (Record<string, Array<calculator2.PartySummaryEntry> | undefined> | undefined);
    PasteItem(raw: string): Result<void>;
    PasteSocketGroup(text: string): Result<number>;
    RebuildParty(): void;
    Redo(): Result<boolean>;
    RemoveGem(group: number, gem: number): Result<void>;
    RemovePartyMember(i: number): void;
    RenameConfigSet(id: number, title: string): void;
    RenameItemSet(id: number, title: string): Result<void>;
    RenameSkillSet(id: number, title: string): Result<void>;
    RenameTreeSpec(specID: number, title: string): void;
    ResetTree(): Result<void>;
    RichNotesDoc(): string;
    RichNotesStatus(): string;
    SelectDisplayItemAffix(control: number, entry: number, slider: number): Result<void>;
    Serialize(): Result<string>;
    SerializeWithStats(player: Array<exposition.SavedStat> | undefined, fullDPS: Array<exposition.SavedFullDPS> | undefined, minion: Array<exposition.SavedStat> | undefined): Result<string>;
    SetActiveConfigSet(id: number): void;
    SetActiveItemSet(id: number): Result<void>;
    SetActiveSkillSet(id: number): Result<void>;
    SetActiveTreeSpec(specID: number): void;
    SetCalcsBuffMode(mode: string): void;
    SetCalcsSectionCollapsed(id: string, subsection: string, collapsed: boolean): void;
    SetCalcsShowMinion(show: boolean): void;
    SetCalcsSkillNumber(n: number): void;
    SetCharacterLevelAutoMode(auto: boolean): void;
    SetCharacterRune(slot: string, runeName: string): Result<void>;
    SetCompareCalcsMinion(index: number): Result<void>;
    SetConfigInput(name: string, value: calculator2.ConfigValue, isDefault: boolean): void;
    SetCustomModifierBlocks(blocks: Array<exposition.CustomBlock> | undefined): void;
    SetDisplayItemAffixRange(control: number, val: number): Result<void>;
    SetDisplayItemQuality(quality: number): Result<void>;
    SetDisplayItemRangeLine(line: number, val: number): Result<void>;
    SetDisplayItemRune(socket: number, runeName: string): Result<void>;
    SetDisplayItemSocketCount(count: number): Result<void>;
    SetExportParty(on: boolean): void;
    SetGem(group: number, gem: number, gemID: string): Result<void>;
    SetGemCorruption(group: number, gem: number, option: number): Result<void>;
    SetGemCount(group: number, gem: number, count: number): Result<void>;
    SetGemEnabled(group: number, gem: number, state: boolean): Result<void>;
    SetGemLevel(group: number, gem: number, level: number): Result<void>;
    SetGemOptions(options: calculator2.GemOptions): void;
    SetGemQuality(group: number, gem: number, quality: number): Result<void>;
    SetLevel(level: number): void;
    SetMainActiveSkill(index: number): void;
    SetMainActiveSkillCalcs(index: number): Result<void>;
    SetMainSocketGroup(index: number): void;
    SetNotes(text: string): void;
    SetPartyBuffer(name: string, text: string): void;
    SetPartyMemberActive(i: number, active: boolean): void;
    SetPartyOptions(destination: string, appendMode: boolean, showAdvanceTools: boolean): void;
    SetRichNotes(plain: string, doc: string): void;
    SetSkillMineCount(calcs: boolean, count: number | undefined): Result<void>;
    SetSkillMinion(calcs: boolean, index: number): Result<void>;
    SetSkillMinionSkill(calcs: boolean, index: number): Result<void>;
    SetSkillMinionSkillStatSet(calcs: boolean, index: number): Result<void>;
    SetSkillStageCount(calcs: boolean, count: number | undefined): Result<void>;
    SetSkillStatSet(calcs: boolean, index: number): Result<void>;
    SetSlotActive(slot: string, state: boolean): Result<void>;
    SetSlotItem(slot: string, id: number): Result<void>;
    SetSocketGroupCount(index: number, count: number): Result<void>;
    SetSocketGroupEnabled(index: number, state: boolean): Result<void>;
    SetSocketGroupIncludeInFullDPS(index: number, state: boolean): Result<void>;
    SetSocketGroupLabel(index: number, label: string): Result<void>;
    SetSocketGroupWeaponSet(index: number, set: number, state: boolean): Result<void>;
    SetTreeNodeNote(nodeID: number, text: string): void;
    SetUseSecondWeaponSet(second: boolean): Result<void>;
    SetWeaponSet(set: number): Result<void>;
    SidebarBreakdownKey(stat: string, childStat: string, breakdown: string, hasBreakdown: boolean, modNames: boolean): Result<exposition.SidebarBreakdownRef>;
    SidebarBreakdowns(): Result<(Record<string, Readonly<exposition.CalcsBreakdown>> | undefined)>;
    SidebarModSection(sd: calculator2.ModSectionData): Result<(Array<calculator2.ModSectionRow> | undefined)>;
    SkillGroups(): Result<(Array<exposition.SkillGroupView> | undefined)>;
    SkillSets(): exposition.SkillSetsView;
    SkillsUndo(redo: boolean): Result<boolean>;
    StartNodePower(stat: string, maxDepth: number): Promise<Result<(exposition.PowerProgress | undefined)>>;
    StepNodePower(n: number): Promise<Result<(exposition.PowerProgress | undefined)>>;
    SyncCalcsSkillSelection(): void;
    TraceNode(trace: Array<number> | undefined, id: number): Result<(exposition.TraceView | undefined)>;
    TreeConversion(): Result<exposition.TreeConversionView>;
    TreeNodeNote(nodeID: number): string;
    TreeSpecAlloc(specID: number): Result<(Array<number> | undefined)>;
    TreeSpecRows(): Result<(Array<exposition.TreeSpecRow> | undefined)>;
    TreeSpecs(): exposition.TreeSpecsView;
    TreeState(): Result<(exposition.TreeState | undefined)>;
    Undo(): Result<boolean>;
    /** Releases the Go resources behind this wrapper. */
    release(): void;
    [Symbol.dispose](): void;
  }
  interface CompareItemCardsView {
    readonly A?: Array<string>;
    readonly B?: Array<string>;
  }
  interface CompareItemSlotView {
    readonly Slot: string;
    readonly Label: string;
    readonly NodeID: number;
    readonly A?: exposition.ItemView;
    readonly B?: exposition.ItemView;
    readonly Missing: boolean;
    readonly AWarn: boolean;
    readonly BWarn: boolean;
  }
  interface CompareItemsView {
    readonly Slots?: Array<exposition.CompareItemSlotView>;
    readonly Jewels?: Array<exposition.CompareItemSlotView>;
  }
  interface CompareOutputs {
    readonly Output?: Record<string, number>;
    readonly Minion?: Record<string, number>;
  }
  interface ConfigSetsView {
    readonly Sets?: Array<calculator2.ConfigSetView>;
    readonly Active: number;
  }
  interface CraftBaseGroup {
    readonly Type: string;
    readonly Bases?: Array<string>;
  }
  interface CustomBlock {
    readonly Title: string;
    readonly Enabled: boolean;
    readonly Text: string;
  }
  interface DisplayItemView {
    readonly ID: number;
    readonly Item: exposition.ItemView;
    readonly Text: string;
    readonly Rarity: string;
    readonly Fits?: Array<string>;
    readonly CanHaveSockets: boolean;
    readonly SocketCount: number;
    readonly Runes?: Array<string>;
    readonly RuneChoices?: Array<exposition.RuneChoiceView>;
  }
  interface GemSortCacheView {
    readonly CanSupport?: Array<boolean>;
    readonly Pending?: Array<boolean>;
  }
  interface GemSortDPSView {
    readonly Base: number;
    readonly DPS?: Array<number>;
  }
  interface ItemCompareBlock {
    readonly Header: string;
    readonly Slot: string;
    readonly Compare: exposition.CompareOutputs;
  }
  interface ItemCompareView {
    readonly Base: exposition.CompareOutputs;
    readonly SkillFlags?: Record<string, boolean>;
    readonly MinionSkillFlags?: Record<string, boolean>;
    readonly Minion: boolean;
    readonly Blocks?: Array<exposition.ItemCompareBlock>;
  }
  interface ItemDBInfo {
    readonly Slots?: Array<string>;
    readonly Types?: Array<string>;
    readonly Leagues?: Array<string>;
    readonly Requirements?: Array<string>;
    readonly Obtainable?: Array<string>;
    readonly SearchModes?: Array<string>;
  }
  interface ItemDBRow {
    readonly Name: string;
    readonly Title: string;
    readonly BaseName: string;
    readonly Rarity: string;
    readonly Type: string;
    readonly PrimarySlot: string;
    readonly Level: number;
    readonly League: string;
    readonly Source: string;
  }
  interface ItemSetView {
    readonly ID: number;
    readonly Title: string;
  }
  interface ItemSlotView {
    readonly Name: string;
    readonly Label: string;
    readonly Parent: string;
    readonly NodeID: number;
    readonly ItemID: number;
    readonly Choices?: Array<number>;
    readonly Activatable: boolean;
    readonly Active: boolean;
  }
  interface ItemView {
    readonly Slot: string;
    readonly ID: number;
    readonly Name?: Array<string>;
    readonly Rarity: string;
    readonly Lines?: Array<Array<string> | undefined>;
  }
  interface ItemsPageView {
    readonly ActiveItemSet: number;
    readonly Sets?: Array<exposition.ItemSetView>;
    readonly UseSecondWeaponSet: boolean;
    readonly WeaponSet: number;
    readonly WeaponSetCount: number;
    readonly Slots?: Array<exposition.ItemSlotView>;
    readonly Items?: Array<exposition.ItemView>;
    readonly RuneSlots?: Array<exposition.RuneSlotView>;
    readonly Display?: exposition.DisplayItemView;
  }
  interface ItemsView {
    readonly UseSecondWeaponSet: boolean;
    readonly WeaponSet: number;
    readonly Items?: Array<exposition.ItemView>;
  }
  interface ModLine {
    readonly Status: exposition.ModLineStatus;
    readonly Extra: string;
    readonly Mods?: Array<exposition.ParsedMod>;
  }
  type ModLineStatus = "blank" | "comment" | "parsed" | "unsupported";
  const ModLineStatus: {
    readonly ModLineBlank: "blank";
    readonly ModLineComment: "comment";
    readonly ModLineParsed: "parsed";
    readonly ModLineUnsupported: "unsupported";
  };
  interface NodeCompareBlockView {
    readonly Header: string;
    readonly PathLength: number;
    readonly Compare: exposition.CompareOutputs;
  }
  interface NodeCompareView {
    readonly Base: exposition.CompareOutputs;
    readonly SkillFlags?: Record<string, boolean>;
    readonly MinionSkillFlags?: Record<string, boolean>;
    readonly Minion: boolean;
    readonly Blocks?: Array<exposition.NodeCompareBlockView>;
    readonly NoChange: string;
  }
  interface NodePowerView {
    readonly IDs?: Array<number>;
    readonly Distance?: Array<number>;
    readonly Single?: Array<number>;
    readonly Path?: Array<number>;
    readonly Offence?: Array<number>;
    readonly Defence?: Array<number>;
    readonly HasSingle?: Array<boolean>;
    readonly HasPath?: Array<boolean>;
    readonly Max?: Array<number>;
  }
  interface NodeTipView {
    readonly PathLines?: Array<string>;
    readonly DistanceToStart: number;
    readonly Granted: boolean;
  }
  interface Outputs {
    readonly Output?: Record<string, number>;
    readonly ReqItemNames?: Record<string, string>;
    readonly Minion?: Record<string, number>;
    readonly ClassName: string;
    readonly AscendClassName: string;
    readonly Level: number;
    readonly SkillFlags?: Record<string, boolean>;
    readonly MinionSkillFlags?: Record<string, boolean>;
    readonly SkillData?: Record<string, boolean>;
    readonly SocketGroups?: Array<calculator2.SocketGroupView>;
    readonly MainSocketGroup: number;
    readonly MainActiveSkill: number;
    readonly MainSkill: calculator2.SkillSelectControls;
    readonly ConfigInputs?: Record<string, Readonly<calculator2.ConfigValue>>;
    readonly SkillDPS?: Array<calculator2.SkillDPS>;
  }
  interface ParsedMod {
    readonly Name: string;
    readonly Type: string;
    readonly Value: string;
    readonly Tags?: Array<string>;
  }
  interface PartyImpactRow {
    readonly Stat: string;
    readonly With: number;
    readonly Without: number;
  }
  interface PartyMember {
    readonly Name: string;
    readonly ClassName: string;
    readonly Ascendancy: string;
    readonly Level: number;
    readonly Destination: string;
    readonly Active: boolean;
    readonly Gives?: Array<string>;
  }
  interface PowerProgress {
    readonly Done: number;
    readonly Tasks: number;
    readonly Total: number;
    readonly Finished: boolean;
  }
  interface PowerStatView {
    readonly Stat: string;
    readonly Label: string;
  }
  interface RangeLineView {
    readonly Label: string;
    readonly Range: number;
  }
  interface RuneChoiceView {
    readonly Name: string;
    readonly Lines?: Array<string>;
  }
  interface RuneSlotView {
    readonly Name: string;
    readonly Label: string;
    readonly Rune: string;
    readonly Choices?: Array<string>;
  }
  interface SavedFullDPS {
    readonly Stat: string;
    readonly Value: number;
    readonly SkillPart: string;
    readonly Source: string;
  }
  interface SavedStat {
    readonly Stat: string;
    readonly Value: number;
  }
  interface SidebarBreakdownRef {
    readonly Key: string;
    readonly Source: string;
  }
  interface SkillGemView {
    readonly ID: string;
    readonly Name: string;
    readonly Level: number;
    readonly Quality: number;
    readonly Count: number;
    readonly Enabled: boolean;
    readonly Support: boolean;
    readonly Color: string;
    readonly Generated: boolean;
    readonly CountShown: boolean;
    readonly CorruptShown: boolean;
    readonly CorruptIndex: number;
    readonly Error: string;
  }
  interface SkillGroupView {
    readonly Label: string;
    readonly UserLabel: string;
    readonly GroupCount: number;
    readonly Slot: string;
    readonly Source: string;
    readonly Enabled: boolean;
    readonly IncludeInFullDPS: boolean;
    readonly Set1: boolean;
    readonly Set2: boolean;
    readonly Set3: boolean;
    readonly WeaponSetLocked: boolean;
    readonly Set1Valid: boolean;
    readonly Set2Valid: boolean;
    readonly Set3Valid: boolean;
    readonly Set1Enabled: boolean;
    readonly Set2Enabled: boolean;
    readonly Set3Enabled: boolean;
    readonly ForcedBoth: boolean;
    readonly Gems?: Array<exposition.SkillGemView>;
  }
  interface SkillSetsView {
    readonly Sets?: Array<calculator2.SkillSetView>;
    readonly Active: number;
  }
  interface TraceView {
    readonly Trace?: Array<number>;
    readonly Hover: boolean;
  }
  interface TreeClassRow {
    readonly Label: string;
    readonly ClassID: number;
    readonly Ascendancies?: Array<string>;
  }
  interface TreeConversionView {
    readonly From: string;
    readonly To: string;
    readonly Saved: number;
    readonly Lost: number;
  }
  interface TreeHover {
    readonly Path?: Array<number>;
    readonly Depends?: Array<number>;
  }
  interface TreeJewel {
    readonly Socket: number;
    readonly Title: string;
    readonly BaseName: string;
    readonly Unique: boolean;
  }
  interface TreeNodeText {
    readonly ID: number;
    readonly Name: string;
    readonly Stats?: Array<string>;
  }
  interface TreeNote {
    readonly ID: number;
    readonly Text: string;
  }
  interface TreeSpecRow {
    readonly Title: string;
    readonly ClassName: string;
    readonly AscendClassName: string;
    readonly Used: number;
    readonly Sockets: number;
    readonly Version: string;
    readonly RespecGold: number;
    readonly RespecPassives: number;
    readonly RespecAscendancy: number;
  }
  interface TreeSpecsView {
    readonly Labels?: Array<string>;
    readonly Active: number;
    readonly Version: string;
  }
  interface TreeState {
    readonly Alloc?: Array<number>;
    readonly AllocMode?: Array<number>;
    readonly Text?: Array<exposition.TreeNodeText>;
    readonly ClassName: string;
    readonly AscendClassBaseName: string;
    readonly Used: number;
    readonly AscUsed: number;
    readonly AttributeIndex: number;
    readonly JewelRadiusIndex?: Array<number>;
    readonly Jewels?: Array<exposition.TreeJewel>;
    readonly Notes?: Array<exposition.TreeNote>;
    readonly LevelAutoMode: boolean;
    readonly Progress: calculator2.PlayerProgress;
  }
  interface TreeVersionOption {
    readonly Value: string;
    readonly Label: string;
  }
  function CraftBases(): Promise<(Array<exposition.CraftBaseGroup> | undefined)>;
  function CraftItemPreview(rarity: number, title: string, base: string): Promise<Result<exposition.ItemView>>;
  function GemList(): Promise<Result<(Array<calculator2.GemListEntry> | undefined)>>;
  function ItemDBLists(kind: string): Promise<exposition.ItemDBInfo>;
  function ItemDBRaw(kind: string, name: string): Promise<Result<string>>;
  function ItemDBTooltip(kind: string, name: string): Promise<Result<exposition.ItemView>>;
  const LatestTreeVersion: string;
  function NewBuild(defaultCharLevel: number, defaultGemQuality: number): Promise<Result<(exposition.Calculator | undefined)>>;
  function ParseBuild(xml: string): Result<(exposition.Calculator | undefined)>;
  function ParseModLines(lines: Array<string> | undefined): (Array<exposition.ModLine> | undefined);
  function PassiveTreeJSON(treeVersion: string): Promise<Result<string>>;
  function PowerStats(): (Array<exposition.PowerStatView> | undefined);
  function Preload(step: (stage: string, done: number, total: number) => void): Promise<Result<void>>;
  function TreeClassList(treeVersion: string): Promise<Result<(Array<exposition.TreeClassRow> | undefined)>>;
  function TreeClasses(treeVersion: string): Promise<Result<(Array<string> | undefined)>>;
  function TreeVersionOptions(): (Array<exposition.TreeVersionOption> | undefined);
}
export declare namespace storage {
  interface DirEntry {
    readonly Name: string;
    readonly Type: storage.DirEntryType;
    readonly Class: string;
    readonly LastEdit: string;
    readonly Level: number;
    readonly Ascendancy: string;
    readonly MainSkill: string;
    readonly Game: string;
  }
  type DirEntryType = "file" | "dir";
  const DirEntryType: {
    readonly DirEntryTypeFile: "file";
    readonly DirEntryTypeDir: "dir";
  };
  function InitializeStorage(list: (bucket: string, dir: string) => (Array<storage.DirEntry> | undefined) | PromiseLike<(Array<storage.DirEntry> | undefined)>, get: (bucket: string, key: string) => (Uint8Array | undefined) | PromiseLike<(Uint8Array | undefined)>, set: (bucket: string, key: string, value: Uint8Array | undefined) => void, exists: (bucket: string, key: string) => boolean | PromiseLike<boolean>, createFolder: (bucket: string, dir: string) => void, del: (bucket: string, path: string) => void): Promise<void>;
}
export function boot(wasm: string | URL | BufferSource): Promise<{ config: typeof config; exposition: typeof exposition; storage: typeof storage }>;
export const initializeCrystalline: () => void;