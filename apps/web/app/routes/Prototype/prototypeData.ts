export type PrototypeVariant = "A" | "B" | "C";
export type PrototypeScenario = "artist" | "album";
export type DedupLevel = "A" | "B" | "C" | "D";
export type WarningKind = "mbid" | "multiartist" | "edition" | "translit" | "partial" | "disjoint" | "duplicate";
export type TrackStatus = "matched" | "fuzzy" | "unmatched" | "duplicate";
export type CoverPattern = "rings" | "waves" | "bars" | "grid";

export interface PrototypeVariantInfo {
  key: PrototypeVariant;
  name: string;
  description: string;
}

export const PROTOTYPE_VARIANTS: readonly PrototypeVariantInfo[] = [
  {
    key: "A",
    name: "Список-аккордеон",
    description: "Один модальный список: компактные строки, раскрытие на месте, липкая сводка внизу.",
  },
  {
    key: "B",
    name: "Мастер-деталь",
    description: "Слева очередь кандидатов с галочками, справа подробное сравнение выбранной пары.",
  },
  {
    key: "C",
    name: "Карточка-ревью",
    description: "Пошаговый разбор по одному кандидату и план слияния с чек-листом и итогом справа.",
  },
];

export const WARNING_KIND_LABEL: Record<WarningKind, string> = {
  mbid: "Разные MBID",
  multiartist: "Мультиартист",
  edition: "Издание / ремастер",
  translit: "Транслит",
  partial: "Частичное совпадение",
  disjoint: "0 общих треков",
  duplicate: "Дубль трека",
};

export function parsePrototypeVariant(value: string | null): PrototypeVariant {
  return PROTOTYPE_VARIANTS.some((variant) => variant.key === value) ? (value as PrototypeVariant) : "A";
}

export function parsePrototypeScenario(value: string | null): PrototypeScenario {
  return value === "album" ? "album" : "artist";
}

export interface MockCoverStyle {
  from: string;
  to: string;
  accent: string;
  ink: string;
  mark: string;
  pattern: CoverPattern;
}

export interface MockRelease {
  id: number;
  title: string;
  artist: string;
  mbid: string | null;
  trackCount: number;
  uniqueTrackCount?: number;
  listens: number;
  conflicts: number;
  cover: MockCoverStyle;
}

export interface DedupWarning {
  kind: WarningKind;
  title: string;
  detail: string;
  blocksAutoSelect?: boolean;
}

export interface PairEdge {
  fromId: number;
  toId: number;
  level: DedupLevel;
  confidence: number;
  note: string;
}

export interface TrackRow {
  key: string;
  releaseId: number;
  title: string;
  targetTitle?: string;
  status: TrackStatus;
  note?: string;
}

export interface DedupCandidate {
  id: string;
  level: DedupLevel;
  confidence: number;
  title: string;
  shortTitle: string;
  reason: string;
  releases: MockRelease[];
  survivorId: number;
  edges: PairEdge[];
  warnings: DedupWarning[];
  matchedTracks: number;
  unmatchedTracks: number;
  bonusTracks: number;
  duplicateEntries: number;
  trackRows: TrackRow[];
}

export interface ScenarioEndpoint {
  id: number;
  title: string;
  meta: string;
}

export interface PrototypeScenarioInfo {
  label: string;
  shortLabel: string;
  heading: string;
  modalTitle: string;
  from: ScenarioEndpoint;
  to: ScenarioEndpoint;
  note: string;
  backTitle: string;
  backSubtitle: string;
  backMeta: string;
  actionLabel: string;
  cover: MockCoverStyle;
}

const RELEASE_4193: MockRelease = {
  id: 4193,
  title: "Грустная девчонка с глазами как у собаки",
  artist: "Пошлая Молли",
  mbid: null,
  trackCount: 6,
  listens: 18,
  conflicts: 2,
  cover: {
    from: "#3f255f",
    to: "#b35492",
    accent: "#f7c9e4",
    ink: "#160f20",
    mark: "Г",
    pattern: "waves",
  },
};

const RELEASE_8365: MockRelease = {
  id: 8365,
  title: "Грустная девчонка с глазами как у собаки",
  artist: "Пошлая Молли",
  mbid: null,
  trackCount: 6,
  listens: 8,
  conflicts: 1,
  cover: {
    from: "#4a296d",
    to: "#c05f98",
    accent: "#ffd1e8",
    ink: "#170f21",
    mark: "Г",
    pattern: "rings",
  },
};

const RELEASE_8617: MockRelease = {
  id: 8617,
  title: "Grustnaja devchonka s glazami kak u sobaki",
  artist: "Пошлая Молли",
  mbid: null,
  trackCount: 6,
  listens: 78,
  conflicts: 0,
  cover: {
    from: "#2f245c",
    to: "#9650a0",
    accent: "#f9d4e8",
    ink: "#120e1d",
    mark: "G",
    pattern: "grid",
  },
};

const RELEASE_4473: MockRelease = {
  id: 4473,
  title: "Грустная девчонка с глазами как у собаки",
  artist: "Пошлая Молли",
  mbid: null,
  trackCount: 5,
  uniqueTrackCount: 4,
  listens: 8,
  conflicts: 1,
  cover: {
    from: "#46265d",
    to: "#a95a91",
    accent: "#f5c2dd",
    ink: "#160e1f",
    mark: "Г",
    pattern: "bars",
  },
};

const TRACK_TITLES_4193 = [
  "Буду твоим пёсиком",
  "Все хотят меня поцеловать",
  "Райские цветы",
  "Гласс",
  "Типичная вечеринка с бассейном",
  "Значит дружба",
];

const TRACK_TITLES_8617 = [
  "Budu tvoim pesikom",
  "Vse khotjat menja potselovat'",
  "Rajskie tcvety",
  "Glass",
  "Tipichnaja vecherinka s basseynom",
  "Znachit druzhba",
];

function matchedRowsForTranslitGroup(releaseId: number): TrackRow[] {
  return TRACK_TITLES_4193.map((title, index) => ({
    key: `${releaseId}-${index}`,
    releaseId,
    title,
    targetTitle: TRACK_TITLES_8617[index],
    status: "fuzzy" as const,
    note: "транслит",
  }));
}

const ARTIST_CANDIDATES: DedupCandidate[] = [
  {
    id: "grustnaya-group",
    level: "A",
    confidence: 100,
    title: "Грустная девчонка с глазами как у собаки",
    shortTitle: "Грустная девчонка…",
    reason: "Точное название и треклист 6/6: 4193 ↔ 8365 — A 100; пары с 8617 совпадают по транслиту — B 90.",
    releases: [RELEASE_4193, RELEASE_8365, RELEASE_8617],
    survivorId: 8617,
    edges: [
      { fromId: 4193, toId: 8365, level: "A", confidence: 100, note: "Точное название и треклист 6/6" },
      { fromId: 8365, toId: 8617, level: "B", confidence: 90, note: "Транслит названия и треков 6/6" },
      { fromId: 4193, toId: 8617, level: "B", confidence: 90, note: "Транслит названия и треков 6/6" },
    ],
    warnings: [
      {
        kind: "translit",
        title: "Транслит названия и треков",
        detail:
          "4193 и 8365 на кириллице, 8617 — латиницей. Треки совпали после транслитерации; проверьте, какое название останется основным.",
      },
    ],
    matchedTracks: 12,
    unmatchedTracks: 0,
    bonusTracks: 0,
    duplicateEntries: 0,
    trackRows: [...matchedRowsForTranslitGroup(4193), ...matchedRowsForTranslitGroup(8365)],
  },
  {
    id: "molli-3",
    level: "B",
    confidence: 90,
    title: "ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3 (Часть 1)",
    shortTitle: "ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3",
    reason: "Треклист совпадает 3/3; название и треки совпали после транслита, «Часть 1» ↔ «Pt. 1».",
    releases: [
      {
        id: 7927,
        title: "ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3 (Часть 1)",
        artist: "Пошлая Молли",
        mbid: "7e4c1a26-5c8b-4f31-9e7f-2a1b8c3d4e5f",
        trackCount: 3,
        listens: 6,
        conflicts: 0,
        cover: {
          from: "#3c0f16",
          to: "#b62d35",
          accent: "#ffd4a3",
          ink: "#1a0b0d",
          mark: "М",
          pattern: "bars",
        },
      },
      {
        id: 8649,
        title: "OCHEN' STRASHNAJA MOLLI 3 (Pt. 1)",
        artist: "Пошлая Молли",
        mbid: null,
        trackCount: 3,
        listens: 5,
        conflicts: 0,
        cover: {
          from: "#2a0b11",
          to: "#93222b",
          accent: "#ffc98a",
          ink: "#16080a",
          mark: "M",
          pattern: "bars",
        },
      },
    ],
    survivorId: 7927,
    edges: [{ fromId: 8649, toId: 7927, level: "B", confidence: 90, note: "Транслит и «Часть 1» ↔ «Pt. 1», 3/3" }],
    warnings: [
      {
        kind: "translit",
        title: "Транслит названия и треков",
        detail:
          "«ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3» ↔ «OCHEN' STRASHNAJA MOLLI 3»; треки «ЛОЛ» ↔ «LOL» и другие совпали после транслитерации.",
      },
      {
        kind: "edition",
        title: "Издание / часть названия",
        detail:
          "«(Часть 1)» ↔ «(Pt. 1)» — часть названия снята при нормализации. Треклист совпадает 3/3, но проверьте, что это одно издание.",
      },
    ],
    matchedTracks: 3,
    unmatchedTracks: 0,
    bonusTracks: 0,
    duplicateEntries: 0,
    trackRows: [
      {
        key: "8649-0",
        releaseId: 8649,
        title: "PORNKHAB KRISMAS KLAB",
        targetTitle: "Порнхаб Крисмас клаб",
        status: "fuzzy",
        note: "транслит",
      },
      {
        key: "8649-1",
        releaseId: 8649,
        title: "CTRL+Zzz",
        targetTitle: "CTRL+Zzz",
        status: "matched",
      },
      {
        key: "8649-2",
        releaseId: 8649,
        title: "LOL",
        targetTitle: "ЛОЛ",
        status: "fuzzy",
        note: "транслит",
      },
    ],
  },
  {
    id: "sposoby",
    level: "C",
    confidence: 67,
    title: "8 способов как бросить…",
    shortTitle: "8 способов как бросить…",
    reason: "Вложенность 5/8: 5 треков совпали, 3 трека останутся только в цели. Название совпало после транслита.",
    releases: [
      {
        id: 5206,
        title: "8 способов как бросить…",
        artist: "Пошлая Молли",
        mbid: null,
        trackCount: 5,
        listens: 5,
        conflicts: 1,
        cover: {
          from: "#5a2c0e",
          to: "#d17b2a",
          accent: "#ffe1a8",
          ink: "#1a0f08",
          mark: "8",
          pattern: "rings",
        },
      },
      {
        id: 8647,
        title: "8 sposobov kak brosit'…",
        artist: "Пошлая Молли",
        mbid: null,
        trackCount: 8,
        listens: 71,
        conflicts: 0,
        cover: {
          from: "#47230b",
          to: "#b96a22",
          accent: "#ffdd9c",
          ink: "#170d07",
          mark: "8",
          pattern: "grid",
        },
      },
    ],
    survivorId: 8647,
    edges: [{ fromId: 5206, toId: 8647, level: "C", confidence: 67, note: "Вложенность 5/8, Jaccard 0.63" }],
    warnings: [
      {
        kind: "partial",
        title: "Частичное совпадение",
        detail: "Совпало 5 из 8 треков цели. Ещё 3 трека есть только в цели — проверьте, не отдельное ли это издание.",
      },
      {
        kind: "translit",
        title: "Транслит названия",
        detail: "«8 способов как бросить…» ↔ «8 sposobov kak brosit'…»: название совпало после транслитерации.",
      },
    ],
    matchedTracks: 5,
    unmatchedTracks: 0,
    bonusTracks: 3,
    duplicateEntries: 0,
    trackRows: [
      { key: "5206-0", releaseId: 5206, title: "Супермаркет", targetTitle: "Supermarket", status: "fuzzy" },
      {
        key: "5206-1",
        releaseId: 5206,
        title: "Любимая песня твоей сестры",
        targetTitle: "Ljubimaja pesnja tvoej sestry",
        status: "fuzzy",
      },
      { key: "5206-2", releaseId: 5206, title: "Lin Ansty", targetTitle: "Lin Ansty", status: "matched" },
      {
        key: "5206-3",
        releaseId: 5206,
        title: "8 способов как бросить…",
        targetTitle: "8 sposobov kak brosit'…",
        status: "fuzzy",
      },
      { key: "5206-4", releaseId: 5206, title: "Песня для друга", targetTitle: "Pesnja dlja druga", status: "fuzzy" },
    ],
  },
  {
    id: "dg-multiartist",
    level: "D",
    confidence: 35,
    title: "D&G",
    shortTitle: "D&G · мультиартист",
    reason: "Одинаковое название, но 0 общих треков и разный набор артистов: 3 артиста против 1.",
    releases: [
      {
        id: 241,
        title: "D&G",
        artist: "Bladee, Thaiboy Digital, Ecco2K",
        mbid: "16deea48-6b7f-4f66-9b1c-5c8a0c7e8d21",
        trackCount: 15,
        listens: 97,
        conflicts: 0,
        cover: {
          from: "#102b40",
          to: "#2a7d9e",
          accent: "#bdf4ff",
          ink: "#08131c",
          mark: "D&G",
          pattern: "waves",
        },
      },
      {
        id: 1606,
        title: "D&G",
        artist: "Ecco2K",
        mbid: null,
        trackCount: 2,
        listens: 16,
        conflicts: 0,
        cover: {
          from: "#0d2436",
          to: "#236a88",
          accent: "#a9e8f5",
          ink: "#071019",
          mark: "DG",
          pattern: "grid",
        },
      },
    ],
    survivorId: 241,
    edges: [{ fromId: 1606, toId: 241, level: "D", confidence: 35, note: "Одинаковое название, 0 общих треков" }],
    warnings: [
      {
        kind: "multiartist",
        title: "Мультиартист: разный состав",
        detail:
          "241: Bladee, Thaiboy Digital, Ecco2K. 1606: Ecco2K. Наборы артистов не совпадают — галочка снята, проверьте вручную.",
        blocksAutoSelect: true,
      },
      {
        kind: "disjoint",
        title: "0 общих треков",
        detail: "Одинаковое название «D&G», но треклисты не пересекаются: 15 треков против 2.",
      },
    ],
    matchedTracks: 0,
    unmatchedTracks: 2,
    bonusTracks: 15,
    duplicateEntries: 0,
    trackRows: [
      { key: "1606-0", releaseId: 1606, title: "D&G, Pt. 1", status: "unmatched", note: "останется бонусом в цели" },
      { key: "1606-1", releaseId: 1606, title: "D&G, Pt. 2", status: "unmatched", note: "останется бонусом в цели" },
    ],
  },
  {
    id: "tds-mbid-conflict",
    level: "B",
    confidence: 90,
    title: "The Downward Spiral (Deluxe Edition)",
    shortTitle: "The Downward Spiral",
    reason: "Треклист совпадает 2/2, название совпало после снятия «Deluxe Edition». У релизов разные MBID.",
    releases: [
      {
        id: 3224,
        title: "The Downward Spiral (Deluxe Edition)",
        artist: "Nine Inch Nails",
        mbid: "1173188d-1c1a-4c7e-9b4f-0a6f5c2d3e11",
        trackCount: 2,
        listens: 2,
        conflicts: 0,
        cover: {
          from: "#1b1a12",
          to: "#6f6418",
          accent: "#f4dc4a",
          ink: "#111108",
          mark: "TDS",
          pattern: "bars",
        },
      },
      {
        id: 6710,
        title: "The Downward Spiral",
        artist: "Nine Inch Nails",
        mbid: "0ce274e3-7b1f-4a2d-8c5e-4f6a1b2c3d44",
        trackCount: 2,
        listens: 6,
        conflicts: 0,
        cover: {
          from: "#11110c",
          to: "#4e4812",
          accent: "#e9d345",
          ink: "#0a0a07",
          mark: "DS",
          pattern: "rings",
        },
      },
    ],
    survivorId: 6710,
    edges: [{ fromId: 3224, toId: 6710, level: "B", confidence: 90, note: "Deluxe Edition снят, треклист 2/2" }],
    warnings: [
      {
        kind: "mbid",
        title: "Разные MBID",
        detail:
          "3224: 1173188d… · 6710: 0ce274e3…. MBID цели останется, MBID источника будет потерян — галочка снята, подтвердите вручную.",
        blocksAutoSelect: true,
      },
      {
        kind: "edition",
        title: "Издание / ремастер",
        detail:
          "«The Downward Spiral (Deluxe Edition)» ↔ «The Downward Spiral» — название совпало после снятия суффикса издания.",
      },
    ],
    matchedTracks: 2,
    unmatchedTracks: 0,
    bonusTracks: 0,
    duplicateEntries: 0,
    trackRows: [
      {
        key: "3224-0",
        releaseId: 3224,
        title: "Mr. Self Destruct",
        targetTitle: "Mr. Self Destruct",
        status: "matched",
      },
      { key: "3224-1", releaseId: 3224, title: "Piggy", targetTitle: "Piggy", status: "matched" },
    ],
  },
  {
    id: "moving-pictures-remaster",
    level: "B",
    confidence: 90,
    title: "Moving Pictures (2011 Remaster)",
    shortTitle: "Moving Pictures · Remaster",
    reason: "Треклист совпадает 3/3; название совпало после снятия «(2011 Remaster)».",
    releases: [
      {
        id: 1012,
        title: "Moving Pictures",
        artist: "Rush",
        mbid: "03e9d5ad-4b7d-4f9c-9e7d-2f5c6a8b1d22",
        trackCount: 3,
        listens: 7,
        conflicts: 0,
        cover: {
          from: "#2a103e",
          to: "#7142a1",
          accent: "#f1ddff",
          ink: "#12071c",
          mark: "MP",
          pattern: "waves",
        },
      },
      {
        id: 2328,
        title: "Moving Pictures (2011 Remaster)",
        artist: "Rush",
        mbid: null,
        trackCount: 3,
        listens: 17,
        conflicts: 0,
        cover: {
          from: "#1f0d30",
          to: "#5c3688",
          accent: "#e6c8ff",
          ink: "#0d0615",
          mark: "MP",
          pattern: "rings",
        },
      },
    ],
    survivorId: 1012,
    edges: [{ fromId: 2328, toId: 1012, level: "B", confidence: 90, note: "«2011 Remaster» снят, треклист 3/3" }],
    warnings: [
      {
        kind: "edition",
        title: "Издание / ремастер",
        detail:
          "«Moving Pictures» ↔ «Moving Pictures (2011 Remaster)»: ремастер может быть отдельным изданием, но треклист совпадает 3/3.",
      },
    ],
    matchedTracks: 3,
    unmatchedTracks: 0,
    bonusTracks: 0,
    duplicateEntries: 0,
    trackRows: [
      { key: "2328-0", releaseId: 2328, title: "Tom Sawyer", targetTitle: "Tom Sawyer", status: "matched" },
      { key: "2328-1", releaseId: 2328, title: "Red Barchetta", targetTitle: "Red Barchetta", status: "matched" },
      { key: "2328-2", releaseId: 2328, title: "Limelight", targetTitle: "Limelight", status: "matched" },
    ],
  },
];

const ALBUM_CANDIDATES: DedupCandidate[] = [
  {
    id: "manual-4473-4193",
    level: "C",
    confidence: 67,
    title: "Грустная девчонка с глазами как у собаки",
    shortTitle: "Грустная девчонка…",
    reason: "4 из 6 треков цели совпали; в источнике 1 дубль трека, 2 бонус-трека останутся в цели.",
    releases: [RELEASE_4473, RELEASE_4193],
    survivorId: 4193,
    edges: [
      {
        fromId: 4473,
        toId: 4193,
        level: "C",
        confidence: 67,
        note: "4 из 6 треков цели, 1 дубль трека в источнике, 2 бонус-трека в цели",
      },
    ],
    warnings: [
      {
        kind: "duplicate",
        title: "Дубль трека в источнике",
        detail:
          "«Буду твоим пёсиком» и «Буду твоим песиком» нормализуются в один трек — обе записи сольются в один трек цели.",
      },
      {
        kind: "partial",
        title: "Частичное совпадение",
        detail: "Совпало 4 из 6 треков цели. 2 трека останутся бонусом в цели, 1 запись-дубль источника схлопнется.",
      },
    ],
    matchedTracks: 4,
    unmatchedTracks: 0,
    bonusTracks: 2,
    duplicateEntries: 1,
    trackRows: [
      {
        key: "4473-0",
        releaseId: 4473,
        title: "Буду твоим пёсиком",
        targetTitle: "Буду твоим пёсиком",
        status: "matched",
      },
      {
        key: "4473-1",
        releaseId: 4473,
        title: "Буду твоим песиком",
        targetTitle: "Буду твоим пёсиком",
        status: "duplicate",
        note: "схлопнется с предыдущей записью",
      },
      {
        key: "4473-2",
        releaseId: 4473,
        title: "Все хотят меня поцеловать",
        targetTitle: "Все хотят меня поцеловать",
        status: "matched",
      },
      { key: "4473-3", releaseId: 4473, title: "Райские цветы", targetTitle: "Райские цветы", status: "matched" },
      {
        key: "4473-4",
        releaseId: 4473,
        title: "Типичная вечеринка с бассейном",
        targetTitle: "Типичная вечеринка с бассейном",
        status: "matched",
      },
    ],
  },
];

const SCENARIOS: Record<PrototypeScenario, PrototypeScenarioInfo> = {
  artist: {
    label: "Слияние артиста",
    shortLabel: "Артист",
    heading: "Слияние артиста",
    modalTitle: "Слияние артистов",
    from: {
      id: 3676,
      title: "Пошлая Молли",
      meta: "дубль · 9 релизов · 123 прослушивания",
    },
    to: {
      id: 1676,
      title: "Пошлая Молли",
      meta: "цель · 28 релизов · 351 прослушивание",
    },
    note: "Mock-набор по мотивам research: часть примеров взята у других артистов, чтобы показать все уровни и предупреждения.",
    backTitle: "Пошлая Молли",
    backSubtitle: "Демо-страница артиста · mock",
    backMeta: "28 релизов · 351 прослушивание · дубль 3676 → цель 1676",
    actionLabel: "Открыть предпросмотр слияния",
    cover: {
      from: "#3a2038",
      to: "#8d4866",
      accent: "#ffe0e9",
      ink: "#180d14",
      mark: "ПМ",
      pattern: "waves",
    },
  },
  album: {
    label: "Ручное слияние альбомов",
    shortLabel: "Альбом",
    heading: "Ручное слияние альбомов",
    modalTitle: "Слияние альбомов",
    from: {
      id: 4473,
      title: "Грустная девчонка…",
      meta: "текущий альбом · 5 записей · 8 прослушиваний",
    },
    to: {
      id: 4193,
      title: "Грустная девчонка…",
      meta: "выбранная цель · 6 треков · 18 прослушиваний",
    },
    note: "Та же логика анализа для пары альбомов, без отдельного экрана дублей: пользователь вручную выбирает цель и отмечает слияние.",
    backTitle: "Грустная девчонка с глазами как у собаки",
    backSubtitle: "Демо-страница альбома · mock",
    backMeta: "5 записей (4 уникальных) · 8 прослушиваний · без MBID",
    actionLabel: "Открыть предпросмотр слияния",
    cover: RELEASE_4473.cover,
  },
};

export function getScenarioInfo(scenario: PrototypeScenario): PrototypeScenarioInfo {
  return SCENARIOS[scenario];
}

export function getScenarioCandidates(scenario: PrototypeScenario): DedupCandidate[] {
  return scenario === "artist" ? ARTIST_CANDIDATES : ALBUM_CANDIDATES;
}
