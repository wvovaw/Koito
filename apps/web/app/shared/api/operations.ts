import { apiClient, unwrap, type Alias, type ImageUploadRequest, type TrackMergeConflictResponse } from "./client";

export type MergeOptions = {
  replaceImage?: boolean;
  createRedirect?: boolean;
  transferMbid?: boolean;
};
export type MergeResult = TrackMergeConflictResponse | undefined;
export type MergeFunc = (from: number, to: number, options?: MergeOptions) => Promise<MergeResult>;

export async function replaceImage(type: string, id: number, form: FormData) {
  const body = form as unknown as ImageUploadRequest;
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(await apiClient.PATCH("/apis/web/v1/artist/{id}/image", { params: { path: { id } }, body }));
    case "album":
      return unwrap(await apiClient.PATCH("/apis/web/v1/album/{id}/image", { params: { path: { id } }, body }));
    default:
      throw new Error(`Unsupported image type: ${type}`);
  }
}

export async function mergeAlbums(from: number, to: number, options?: MergeOptions): Promise<MergeResult> {
  return unwrap(
    await apiClient.POST("/apis/web/v1/album/{id}/merge", {
      params: { path: { id: to } },
      body: { merge_from_id: from, replace_image: options?.replaceImage ?? false },
    }),
  );
}

export async function mergeArtists(from: number, to: number, options?: MergeOptions): Promise<MergeResult> {
  return unwrap(
    await apiClient.POST("/apis/web/v1/artist/{id}/merge", {
      params: { path: { id: to } },
      body: {
        merge_from_id: from,
        replace_image: options?.replaceImage ?? false,
        transfer_mbid: options?.transferMbid ?? false,
      },
    }),
  );
}

export async function mergeTracks(from: number, to: number, options?: MergeOptions): Promise<MergeResult> {
  return unwrap(
    await apiClient.POST("/apis/web/v1/track/{id}/merge", {
      params: { path: { id: to } },
      body: { merge_from_id: from, create_redirect: options?.createRedirect ?? false },
    }),
  );
}

export async function swapTrackTitleArtist(id: number, options?: { clearMbid?: boolean }) {
  return unwrap(
    await apiClient.POST("/apis/web/v1/track/{id}/swap", {
      params: { path: { id } },
      body: { clear_mbid: options?.clearMbid ?? true },
    }),
  );
}

export async function deleteListen(id: number) {
  return unwrap(await apiClient.DELETE("/apis/web/v1/listens/{id}", { params: { path: { id } } }));
}

export async function submitListen(trackId: number, ts: Date) {
  return unwrap(
    await apiClient.POST("/apis/web/v1/listens", {
      body: {
        track_id: trackId,
        unix: Math.floor(ts.getTime() / 1000),
        client: "Koito Web UI",
      },
    }),
  );
}

export async function deleteCatalogItem(type: string, id: number) {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(await apiClient.DELETE("/apis/web/v1/artist/{id}", { params: { path: { id } } }));
    case "album":
      return unwrap(await apiClient.DELETE("/apis/web/v1/album/{id}", { params: { path: { id } } }));
    case "track":
      return unwrap(await apiClient.DELETE("/apis/web/v1/track/{id}", { params: { path: { id } } }));
    default:
      throw new Error(`Unsupported item type: ${type}`);
  }
}

export async function updateMusicBrainzId(type: string, id: number, mbid: string) {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(await apiClient.PATCH("/apis/web/v1/artist/{id}", { params: { path: { id } }, body: { mbid } }));
    case "album":
      return unwrap(await apiClient.PATCH("/apis/web/v1/album/{id}", { params: { path: { id } }, body: { mbid } }));
    case "track":
      return unwrap(await apiClient.PATCH("/apis/web/v1/track/{id}", { params: { path: { id } }, body: { mbid } }));
    default:
      throw new Error(`Unsupported item type: ${type}`);
  }
}

export async function getAliases(type: string, id: number): Promise<Alias[]> {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(await apiClient.GET("/apis/web/v1/artist/{id}/aliases", { params: { path: { id } } }));
    case "album":
      return unwrap(await apiClient.GET("/apis/web/v1/album/{id}/aliases", { params: { path: { id } } }));
    case "track":
      return unwrap(await apiClient.GET("/apis/web/v1/track/{id}/aliases", { params: { path: { id } } }));
    default:
      throw new Error(`Unsupported alias type: ${type}`);
  }
}

export async function createAlias(type: string, id: number, alias: string) {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(
        await apiClient.POST("/apis/web/v1/artist/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    case "album":
      return unwrap(
        await apiClient.POST("/apis/web/v1/album/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    case "track":
      return unwrap(
        await apiClient.POST("/apis/web/v1/track/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    default:
      throw new Error(`Unsupported alias type: ${type}`);
  }
}

export async function deleteAlias(type: string, id: number, alias: string) {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(
        await apiClient.DELETE("/apis/web/v1/artist/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    case "album":
      return unwrap(
        await apiClient.DELETE("/apis/web/v1/album/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    case "track":
      return unwrap(
        await apiClient.DELETE("/apis/web/v1/track/{id}/aliases", { params: { path: { id } }, body: { alias } }),
      );
    default:
      throw new Error(`Unsupported alias type: ${type}`);
  }
}

export async function setPrimaryAlias(type: string, id: number, alias: string) {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(
        await apiClient.PATCH("/apis/web/v1/artist/{id}/aliases/primary", {
          params: { path: { id } },
          body: { alias },
        }),
      );
    case "album":
      return unwrap(
        await apiClient.PATCH("/apis/web/v1/album/{id}/aliases/primary", {
          params: { path: { id } },
          body: { alias },
        }),
      );
    case "track":
      return unwrap(
        await apiClient.PATCH("/apis/web/v1/track/{id}/aliases/primary", {
          params: { path: { id } },
          body: { alias },
        }),
      );
    default:
      throw new Error(`Unsupported alias type: ${type}`);
  }
}
