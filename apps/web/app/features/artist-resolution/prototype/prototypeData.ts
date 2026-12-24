import type { Artist, ImageList } from "~/shared/api/client";

export type PrototypeVariant = "A" | "B" | "C";

export const PROTOTYPE_VARIANTS: readonly { key: PrototypeVariant; name: string }[] = [
  { key: "A", name: "Candidate cards" },
  { key: "B", name: "Master–detail" },
  { key: "C", name: "Comparison table" },
];

export function parsePrototypeVariant(value: string | null): PrototypeVariant {
  return PROTOTYPE_VARIANTS.some((variant) => variant.key === value) ? (value as PrototypeVariant) : "A";
}

export interface PrototypeCandidate {
  mbid: string;
  name: string;
  disambiguation: string | null;
  country: string | null;
  area: string | null;
  type: string | null;
  gender: string | null;
  begin: string | null;
  end: string | null;
  ended: boolean;
  score: number;
  aliases: string[];
  imageUrl: string | null;
}

export interface PrototypeArtist extends Artist {
  candidates?: PrototypeCandidate[];
  totalCandidateCount?: number;
}

export interface PrototypeChoice {
  mbid: string;
  label: string;
  country: string | null;
  candidate?: PrototypeCandidate;
}

const emptyImage: ImageList = { xs: "", small: "", medium: "", large: "", xl: "" };

function artist(
  id: number,
  name: string,
  listenCount: number,
  overrides: Partial<PrototypeArtist> = {},
): PrototypeArtist {
  return {
    id,
    name,
    aliases: [],
    image: emptyImage,
    listen_count: listenCount,
    musicbrainz_id: null,
    time_listened: 0,
    first_listen: 0,
    all_time_rank: 0,
    resolution_status: "needs_review",
    ...overrides,
  };
}

const motoramaCandidates: PrototypeCandidate[] = [
  {
    mbid: "c7bee23e-f9bb-4dee-b1e3-5d49f81cde11",
    name: "Motorama",
    disambiguation: "Russian band",
    country: "RU",
    area: "Russia",
    type: "Group",
    gender: null,
    begin: "2006",
    end: null,
    ended: false,
    score: 100,
    aliases: [],
    imageUrl: "/prototype-candidates/motorama-ru.jpg",
  },
  {
    mbid: "deb43a74-c080-4181-9e53-6e9315c9721f",
    name: "Motorama",
    disambiguation: "Italian alternative garage rock female duo from Rome",
    country: "IT",
    area: "Italy",
    type: "Group",
    gender: null,
    begin: null,
    end: null,
    ended: false,
    score: 94,
    aliases: [],
    imageUrl: "/prototype-candidates/motorama-alt.jpg",
  },
  {
    mbid: "42bc8760-1d32-43f2-b8c9-73b0d075341f",
    name: "Motorama",
    disambiguation: "rockabilly from Argentina",
    country: "AR",
    area: "Argentina",
    type: null,
    gender: null,
    begin: null,
    end: null,
    ended: false,
    score: 93,
    aliases: [],
    imageUrl: null,
  },
  {
    mbid: "595e4e41-ff42-45f3-944e-78eb8d0dd7da",
    name: "Motorama",
    disambiguation: "Vancouver punk",
    country: null,
    area: null,
    type: null,
    gender: null,
    begin: null,
    end: null,
    ended: false,
    score: 89,
    aliases: [],
    imageUrl: null,
  },
];

const placeboCandidates: PrototypeCandidate[] = [
  {
    mbid: "847e8284-8582-4b0e-9c26-b042a4f49e57",
    name: "Placebo",
    disambiguation: "UK alternative rock band",
    country: "GB",
    area: "United Kingdom",
    type: "Group",
    gender: null,
    begin: "1994",
    end: null,
    ended: false,
    score: 100,
    aliases: ["placeo", "プラシーボ"],
    imageUrl: "/prototype-candidates/placebo.jpg",
  },
  {
    mbid: "81b9963b-7ff7-47f7-9afb-fe454d8db43c",
    name: "Placebo",
    disambiguation: "70s Belgian jazz/funk band led by Marc Moulin",
    country: "BE",
    area: "Belgium",
    type: "Group",
    gender: null,
    begin: "1971",
    end: "1976",
    ended: true,
    score: 75,
    aliases: [],
    imageUrl: null,
  },
  {
    mbid: "979a39b4-2df9-4767-a3ca-7940e8aff05a",
    name: "Placebo",
    disambiguation: "90s Calgary alternative rock band",
    country: "CA",
    area: "Canada",
    type: "Group",
    gender: null,
    begin: null,
    end: null,
    ended: true,
    score: 71,
    aliases: [],
    imageUrl: null,
  },
  {
    mbid: "993e33cc-e787-4290-80f3-abb0b1566f7c",
    name: "Placebo",
    disambiguation: "UK wave band of 1980s",
    country: null,
    area: null,
    type: "Group",
    gender: null,
    begin: null,
    end: null,
    ended: false,
    score: 70,
    aliases: [],
    imageUrl: null,
  },
];

const marilynCandidates: PrototypeCandidate[] = [
  {
    mbid: "5dfdca28-9ddc-4853-933c-8bc97d87beec",
    name: "Marilyn Manson",
    disambiguation: "the band",
    country: "US",
    area: "United States",
    type: "Group",
    gender: null,
    begin: "1989",
    end: null,
    ended: false,
    score: 100,
    aliases: ["M. Manson", "The Spooky Kids", "Marilyn Manson & the Spooky Kids", "マリリン・マンソン"],
    imageUrl: "/prototype-candidates/marilyn-manson.jpg",
  },
  {
    mbid: "80cadd99-f560-41e3-babd-16292bbd248a",
    name: "Marilyn Manson",
    disambiguation: "the person",
    country: "US",
    area: "United States",
    type: "Person",
    gender: "male",
    begin: "1969-01-05",
    end: null,
    ended: false,
    score: 72,
    aliases: ["Brian Warner", "Brian Hugh Warner", "Mr. Manson"],
    imageUrl: null,
  },
];

const nirvanaCandidates: PrototypeCandidate[] = [
  {
    mbid: "5b11f4ce-a62d-471e-81fc-a69a8278c7da",
    name: "Nirvana",
    disambiguation: "1980s–1990s US grunge band",
    country: "US",
    area: "United States",
    type: "Group",
    gender: null,
    begin: "1987",
    end: "1994-04-05",
    ended: true,
    score: 100,
    aliases: ["Nirvana US", "ニルヴァーナ"],
    imageUrl: "/prototype-candidates/nirvana.jpg",
  },
  {
    mbid: "9282c8b4-ca0b-4c6b-b7e3-4f7762dfc4d6",
    name: "Nirvana",
    disambiguation: "60s band from the UK",
    country: "GB",
    area: "United Kingdom",
    type: "Group",
    gender: null,
    begin: "1967",
    end: null,
    ended: false,
    score: 75,
    aliases: [],
    imageUrl: null,
  },
  {
    mbid: "c49d69dc-e008-47cf-b5ff-160fafb1fe1f",
    name: "Nirvana",
    disambiguation: "’70s French band from Martigues",
    country: "FR",
    area: "France",
    type: "Group",
    gender: null,
    begin: null,
    end: null,
    ended: false,
    score: 61,
    aliases: [],
    imageUrl: null,
  },
  {
    mbid: "85af0709-95db-4fbc-801a-120e9f4766d0",
    name: "Nirvana",
    disambiguation: "early 1980s Finnish punk band",
    country: "FI",
    area: "Finland",
    type: "Group",
    gender: null,
    begin: null,
    end: null,
    ended: true,
    score: 61,
    aliases: [],
    imageUrl: null,
  },
];

export const PROTOTYPE_ARTISTS: PrototypeArtist[] = [
  artist(1382, "Motorama", 269, {
    resolution_reason: "ambiguous",
    candidates: motoramaCandidates,
  }),
  artist(17, "TOKYOPILL", 250, {
    musicbrainz_id: "21e4bf05-8bc9-4fea-a3ab-25631c2951e4",
    resolution_reason: "no_country",
  }),
  artist(102, "Placebo", 231, {
    resolution_reason: "ambiguous",
    candidates: placeboCandidates,
  }),
  artist(55, "Nirvana", 173, {
    resolution_reason: "ambiguous",
    candidates: nirvanaCandidates,
    totalCandidateCount: 43,
  }),
  artist(500, "Krovostok", 155, {
    resolution_reason: "not_found",
  }),
  artist(2686, "Marilyn Manson", 140, {
    resolution_reason: "ambiguous",
    candidates: marilynCandidates,
  }),
];
