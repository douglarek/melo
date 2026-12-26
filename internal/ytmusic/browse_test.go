package ytmusic

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestParseAlbumKeepsHeaderArtistOnTracks(t *testing.T) {
	raw := []byte(`{
		"contents": {
			"twoColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"musicResponsiveHeaderRenderer": {
										"title": {"runs": [{"text": "琥珀色的情话"}]},
										"straplineTextOne": {
											"runs": [
												{"text": "专辑", "navigationEndpoint": {"browseEndpoint": {"browseId": "FEmusic_new_releases"}}},
												{"text": " • "},
												{"text": "周传雄", "navigationEndpoint": {"browseEndpoint": {"browseId": "UCGh_v5aXDXCanMfU6O31JXw"}}}
											]
										},
										"subtitle": {"runs": [{"text": "单曲"}, {"text": " • "}, {"text": "2026年"}]},
										"thumbnail": {"musicThumbnailRenderer": {"thumbnail": {"thumbnails": [
											{"url": "https://example/cover.jpg", "width": 544, "height": 544}
										]}}}
									}
								}]
							}
						}
					}
				}],
				"secondaryContents": {
					"sectionListRenderer": {
						"contents": [{
							"musicShelfRenderer": {
								"contents": [{
									"musicResponsiveListItemRenderer": {
										"flexColumns": [
											{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "琥珀色的情话"}]}}},
											{"musicResponsiveListItemFlexColumnRenderer": {"text": {}}},
											{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "播放次数：4.8万"}]}}}
										],
										"fixedColumns": [{
											"musicResponsiveListItemFixedColumnRenderer": {"text": {"runs": [{"text": "4:34"}]}}
										}],
										"playlistItemData": {"videoId": "HZKq239-Bpk"}
									}
								}]
							}
						}]
					}
				}
			}
		}
	}`)

	al, err := parseAlbumResponse(raw, "MPREb_nLfdlDLvDnQ")
	if err != nil {
		t.Fatalf("parseAlbumResponse: %v", err)
	}

	if len(al.Artists) != 1 || al.Artists[0].Name != "周传雄" || al.Artists[0].ID != "UCGh_v5aXDXCanMfU6O31JXw" {
		t.Fatalf("album artists = %+v, want 周传雄", al.Artists)
	}
	if al.Year != "2026年" {
		t.Errorf("album year = %q, want 2026年", al.Year)
	}
	if len(al.Tracks) != 1 {
		t.Fatalf("album tracks = %d, want 1", len(al.Tracks))
	}
	track := al.Tracks[0]
	if len(track.Artists) != 1 || track.Artists[0].Name != "周传雄" {
		t.Errorf("track artists = %+v, want the album artist", track.Artists)
	}
	if track.Album.ID != "MPREb_nLfdlDLvDnQ" || track.Album.Name != "琥珀色的情话" {
		t.Errorf("track album = %+v", track.Album)
	}
	if track.DurationMs != 274000 {
		t.Errorf("track duration = %d, want 274000", track.DurationMs)
	}
	if track.Thumbnail == "" || track.Thumbnail != al.Thumbnail {
		t.Errorf("track thumbnail = %q, album thumbnail = %q", track.Thumbnail, al.Thumbnail)
	}
}

func TestParseSectionsKeepsMoodsAndGenres(t *testing.T) {
	raw := []byte(`{
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"musicCarouselShelfRenderer": {
										"header": {
											"musicCarouselShelfBasicHeaderRenderer": {
												"title": {"runs": [{"text": "心情与流派"}]}
											}
										},
										"contents": [{
											"musicNavigationButtonRenderer": {
												"buttonText": {"runs": [{"text": "华语/粤语流行音乐"}]},
												"clickCommand": {
													"browseEndpoint": {
														"browseId": "FEmusic_moods_and_genres_category",
														"params": "ggMPOg1uX2hXVUQwc0JTNXlE"
													}
												},
												"solid": {"leftStripeColor": 4294936963}
											}
										}]
									}
								}]
							}
						}
					}
				}]
			}
		}
	}`)

	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	sections := parseSections(root)
	if len(sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(sections))
	}
	sec := sections[0]
	if sec.Title != "心情与流派" || sec.Layout != "moods" {
		t.Fatalf("section = %+v", sec)
	}
	if len(sec.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(sec.Items))
	}
	item := sec.Items[0]
	if item.Type != "mood" || item.Title != "华语/粤语流行音乐" || item.Params != "ggMPOg1uX2hXVUQwc0JTNXlE" || item.Color != 4294936963 {
		t.Fatalf("mood item = %+v", item)
	}
}

// The home feed's first page names the sections after it through a
// continuation token, and a continuation response carries its sections on
// their own.
func TestParseHomeFeedContinuation(t *testing.T) {
	initial := []byte(`{
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"musicCarouselShelfRenderer": {
										"header": {"musicCarouselShelfBasicHeaderRenderer": {"title": {"runs": [{"text": "歌曲合辑"}]}}},
										"contents": [{
											"musicTwoRowItemRenderer": {
												"title": {"runs": [{"text": "七里香"}]},
												"subtitle": {"runs": [{"text": "周杰伦"}]},
												"navigationEndpoint": {"watchEndpoint": {"videoId": "vid-1"}}
											}
										}]
									}
								}],
								"continuations": [{"nextContinuationData": {"continuation": "home-page-2"}}]
							}
						}
					}
				}]
			}
		}
	}`)
	var initialRoot map[string]any
	if err := json.Unmarshal(initial, &initialRoot); err != nil {
		t.Fatal(err)
	}
	sections, token := parseSectionsPage(initialRoot)
	if len(sections) != 1 || sections[0].Title != "歌曲合辑" || len(sections[0].Items) != 1 {
		t.Fatalf("initial sections = %+v, want 歌曲合辑 with one song", sections)
	}
	if token != "home-page-2" {
		t.Fatalf("initial continuation = %q, want home-page-2", token)
	}

	more := []byte(`{
		"continuationContents": {
			"sectionListContinuation": {
				"contents": [{
					"musicCarouselShelfRenderer": {
						"header": {"musicCarouselShelfBasicHeaderRenderer": {"title": {"runs": [{"text": "每日发现"}]}}},
						"contents": [{
							"musicTwoRowItemRenderer": {
								"title": {"runs": [{"text": "晴天"}]},
								"subtitle": {"runs": [{"text": "周杰伦"}]},
								"navigationEndpoint": {"watchEndpoint": {"videoId": "vid-2"}}
							}
						}]
					}
				}],
				"continuations": [{"nextContinuationData": {"continuation": "home-page-3"}}]
			}
		}
	}`)
	var moreRoot map[string]any
	if err := json.Unmarshal(more, &moreRoot); err != nil {
		t.Fatal(err)
	}
	sections, token = parseSectionsPage(moreRoot)
	if len(sections) != 1 || sections[0].Title != "每日发现" || len(sections[0].Items) != 1 {
		t.Fatalf("continuation sections = %+v, want 每日发现 with one song", sections)
	}
	if token != "home-page-3" {
		t.Fatalf("continuation token = %q, want home-page-3", token)
	}
}

func TestParseSectionsKeepsGridShelves(t *testing.T) {
	raw := []byte(`{
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"gridRenderer": {
										"header": {
											"gridHeaderRenderer": {
												"title": {"runs": [{"text": "精选播放列表"}]}
											}
										},
										"items": [{
											"musicTwoRowItemRenderer": {
												"title": {"runs": [{"text": "1980年代西洋金曲精选"}]},
												"subtitle": {"runs": [{"text": "Michael Jackson"}]},
												"navigationEndpoint": {
													"browseEndpoint": {
														"browseId": "VLRDCLAK5uy_lMzHW51iFg1Kx0d_2EHpzbOgCrwtu8cgI",
														"browseEndpointContextSupportedConfigs": {
															"browseEndpointContextMusicConfig": {
																"pageType": "MUSIC_PAGE_TYPE_PLAYLIST"
															}
														}
													}
												}
											}
										}]
									}
								}]
							}
						}
					}
				}]
			}
		}
	}`)

	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	sections := parseSections(root)
	if len(sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(sections))
	}
	sec := sections[0]
	if sec.Title != "精选播放列表" || len(sec.Items) != 1 {
		t.Fatalf("section = %+v", sec)
	}
	item := sec.Items[0]
	if item.Type != "playlist" || item.Title != "1980年代西洋金曲精选" {
		t.Fatalf("grid item = %+v", item)
	}
}

func TestParseSectionsHandlesGridWithoutHeader(t *testing.T) {
	root := map[string]any{
		"contents": map[string]any{
			"singleColumnBrowseResultsRenderer": map[string]any{
				"tabs": []any{map[string]any{
					"tabRenderer": map[string]any{
						"content": map[string]any{
							"sectionListRenderer": map[string]any{
								"contents": []any{map[string]any{
									"gridRenderer": map[string]any{
										"items": []any{map[string]any{
											"musicTwoRowItemRenderer": map[string]any{
												"title": map[string]any{"runs": []any{map[string]any{"text": "无标题网格"}}},
												"navigationEndpoint": map[string]any{
													"browseEndpoint": map[string]any{"browseId": "VL123"},
												},
											},
										}},
									},
								}},
							},
						},
					},
				}},
			},
		},
	}

	sections := parseSections(root)
	if len(sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(sections))
	}
	if sections[0].Title != "" || len(sections[0].Items) != 1 || sections[0].Items[0].Title != "无标题网格" {
		t.Fatalf("section = %+v", sections[0])
	}
}

func TestParseSectionsKeepsHeaderlessNavigationGrid(t *testing.T) {
	root := map[string]any{
		"contents": map[string]any{
			"singleColumnBrowseResultsRenderer": map[string]any{
				"tabs": []any{map[string]any{
					"tabRenderer": map[string]any{
						"content": map[string]any{
							"sectionListRenderer": map[string]any{
								"contents": []any{map[string]any{
									"gridRenderer": map[string]any{
										"items": []any{
											map[string]any{"musicNavigationButtonRenderer": map[string]any{
												"buttonText": map[string]any{"runs": []any{map[string]any{"text": "新发行"}}},
												"clickCommand": map[string]any{"browseEndpoint": map[string]any{
													"browseId": "FEmusic_new_releases",
												}},
												"iconStyle": map[string]any{"icon": map[string]any{
													"iconType": "MUSIC_NEW_RELEASE",
												}},
											}},
											map[string]any{"musicNavigationButtonRenderer": map[string]any{
												"buttonText": map[string]any{"runs": []any{map[string]any{"text": "排行榜"}}},
												"clickCommand": map[string]any{"browseEndpoint": map[string]any{
													"browseId": "FEmusic_charts",
												}},
												"iconStyle": map[string]any{"icon": map[string]any{
													"iconType": "TRENDING_UP",
												}},
											}},
										},
									},
								}},
							},
						},
					},
				}},
			},
		},
	}

	sections := parseSections(root)
	if len(sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(sections))
	}
	sec := sections[0]
	if sec.Layout != "shortcuts" || len(sec.Items) != 2 {
		t.Fatalf("section = %+v", sec)
	}
	if sec.Items[0].Title != "新发行" || sec.Items[0].Type != "shortcut" || sec.Items[0].Icon != "MUSIC_NEW_RELEASE" || sec.Items[0].ID != "FEmusic_new_releases" {
		t.Fatalf("first shortcut = %+v", sec.Items[0])
	}
	if sec.Items[1].Title != "排行榜" || sec.Items[1].Type != "shortcut" || sec.Items[1].Icon != "TRENDING_UP" || sec.Items[1].ID != "FEmusic_charts" {
		t.Fatalf("second shortcut = %+v", sec.Items[1])
	}
}

func TestParseSectionsMarksNavigationGridAsMoods(t *testing.T) {
	root := map[string]any{
		"contents": map[string]any{
			"singleColumnBrowseResultsRenderer": map[string]any{
				"tabs": []any{map[string]any{
					"tabRenderer": map[string]any{
						"content": map[string]any{
							"sectionListRenderer": map[string]any{
								"contents": []any{map[string]any{
									"gridRenderer": map[string]any{
										"header": map[string]any{"gridHeaderRenderer": map[string]any{
											"title": map[string]any{"runs": []any{map[string]any{"text": "心情和场景"}}},
										}},
										"items": []any{
											map[string]any{"musicNavigationButtonRenderer": map[string]any{
												"buttonText": map[string]any{"runs": []any{map[string]any{"text": "悲伤"}}},
												"clickCommand": map[string]any{"browseEndpoint": map[string]any{
													"browseId": "FEmusic_moods_and_genres_category",
													"params":   "sad-params",
												}},
											}},
										},
									},
								}},
							},
						},
					},
				}},
			},
		},
	}

	sections := parseSections(root)
	if len(sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(sections))
	}
	sec := sections[0]
	if sec.Title != "心情和场景" || sec.Layout != "moods" || len(sec.Items) != 1 {
		t.Fatalf("section = %+v", sec)
	}
	if sec.Items[0].Title != "悲伤" || sec.Items[0].Params != "sad-params" {
		t.Fatalf("item = %+v", sec.Items[0])
	}
}

func TestContinuationItemsReadsAppendAction(t *testing.T) {
	root := map[string]any{
		"onResponseReceivedActions": []any{
			map[string]any{
				"appendContinuationItemsAction": map[string]any{
					"continuationItems": []any{
						map[string]any{"musicResponsiveListItemRenderer": map[string]any{}},
						map[string]any{"continuationItemRenderer": map[string]any{
							"continuationEndpoint": map[string]any{
								"continuationCommand": map[string]any{"token": "next-page"},
							},
						}},
					},
				},
			},
		},
	}
	items, token := continuationItems(root)
	if len(items) != 2 || token != "next-page" {
		t.Fatalf("items=%d token=%q", len(items), token)
	}
}

func TestFindShelfContentsReadsContinuationItem(t *testing.T) {
	shelf := map[string]any{
		"contents": []any{
			map[string]any{"musicResponsiveListItemRenderer": map[string]any{}},
			map[string]any{"continuationItemRenderer": map[string]any{
				"continuationEndpoint": map[string]any{
					"continuationCommand": map[string]any{"token": "next-page"},
				},
			}},
		},
	}
	items, token := findShelfContents([]any{
		map[string]any{"musicPlaylistShelfRenderer": shelf},
	})
	if len(items) != 2 || token != "next-page" {
		t.Fatalf("items=%d token=%q", len(items), token)
	}
}

func TestPlaylistTrackCount(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{"134 首歌曲 • 超过 6 小时", 134},
		{"1,234 songs • 8 hours", 1234},
		{"自动播放列表 • 2026", 0},
	}
	for _, tc := range tests {
		header := map[string]any{
			"secondSubtitle": map[string]any{"runs": []any{map[string]any{"text": tc.text}}},
		}
		if got := playlistTrackCount(header); got != tc.want {
			t.Errorf("playlistTrackCount(%q) = %d, want %d", tc.text, got, tc.want)
		}
	}
}

func TestParseChartCountriesMapsByEntityKey(t *testing.T) {
	option := func(name, key string, selected bool) map[string]any {
		item := map[string]any{
			"title":             map[string]any{"runs": []any{map[string]any{"text": name}}},
			"formItemEntityKey": key,
		}
		if !selected {
			item["selectedCommand"] = map[string]any{}
		}
		return map[string]any{"musicMultiSelectMenuItemRenderer": item}
	}
	choice := func(key, code string, selected bool) map[string]any {
		return map[string]any{
			"entityKey": key,
			"payload": map[string]any{
				"musicFormBooleanChoice": map[string]any{
					"opaqueToken": code,
					"selected":    selected,
				},
			},
		}
	}

	root := map[string]any{
		"contents": map[string]any{
			"singleColumnBrowseResultsRenderer": map[string]any{
				"tabs": []any{map[string]any{
					"tabRenderer": map[string]any{
						"content": map[string]any{
							"sectionListRenderer": map[string]any{
								"contents": []any{map[string]any{
									"musicShelfRenderer": map[string]any{
										"subheaders": []any{map[string]any{
											"musicSideAlignedItemRenderer": map[string]any{
												"startItems": []any{map[string]any{
													"musicSortFilterButtonRenderer": map[string]any{
														"menu": map[string]any{
															"musicMultiSelectMenuRenderer": map[string]any{
																"options": []any{
																	option("印度", "key-in", true),
																	option("印度尼西亚", "key-id", false),
																},
															},
														},
													},
												}},
											},
										}},
									},
								}},
							},
						},
					},
				}},
			},
		},
		"frameworkUpdates": map[string]any{
			"entityBatchUpdate": map[string]any{
				// Deliberately not in menu order.
				"mutations": []any{
					choice("key-id", "ID", false),
					choice("key-in", "IN", true),
				},
			},
		},
	}

	countries, selected := parseChartCountries(root)
	if selected != "IN" {
		t.Fatalf("selected = %q, want IN", selected)
	}
	if len(countries) != 2 || countries[0] != (ChartCountry{Code: "IN", Name: "印度"}) || countries[1] != (ChartCountry{Code: "ID", Name: "印度尼西亚"}) {
		t.Fatalf("countries = %+v", countries)
	}
}

func TestAlbumArtistsFromHeader(t *testing.T) {
	tests := []struct {
		name string
		runs []any
		want string
	}{
		{
			name: "single artist",
			runs: []any{
				map[string]any{"text": "周传雄", "navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "UCGh_v5aXDXCanMfU6O31JXw"}}},
			},
			want: "周传雄",
		},
		{
			name: "album label and artist",
			runs: []any{
				map[string]any{"text": "Album", "navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "FEmusic_new_releases"}}},
				map[string]any{"text": " • "},
				map[string]any{"text": "周传雄", "navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "UCGh_v5aXDXCanMfU6O31JXw"}}},
			},
			want: "周传雄",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			header := map[string]any{"straplineTextOne": map[string]any{"runs": tc.runs}}
			artists := albumArtistsFromHeader(header)
			if len(artists) != 1 || artists[0].Name != tc.want {
				t.Fatalf("artists = %+v, want %q", artists, tc.want)
			}
		})
	}
}

func TestParseResponsiveArtistCardWithPlayVideoID(t *testing.T) {
	r := map[string]any{
		"flexColumns": []any{
			map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{"text": map[string]any{"runs": []any{map[string]any{"text": "Seyi Vibez"}}}}},
			map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{"text": map[string]any{"runs": []any{map[string]any{"text": "456万位订阅者"}}}}},
		},
		"playlistItemData": map[string]any{"videoId": "top-song-video"},
		"navigationEndpoint": map[string]any{
			"browseEndpoint": map[string]any{
				"browseId": "UCartist",
				"browseEndpointContextSupportedConfigs": map[string]any{
					"browseEndpointContextMusicConfig": map[string]any{"pageType": "MUSIC_PAGE_TYPE_ARTIST"},
				},
			},
		},
	}
	item := parseResponsiveAsCard(r)
	if item.Type != "artist" || item.ID != "UCartist" || item.Track != nil {
		t.Fatalf("item = %+v, want artist UCartist without track", item)
	}
}

func TestParseAlbumUnavailableResponseReturnsError(t *testing.T) {
	for _, data := range []string{`{}`, `{"contents":{}}`, `{"contents":{"twoColumnBrowseResultsRenderer":{}}}`} {
		if _, err := parseAlbumResponse([]byte(data), "MPREb_missing"); err == nil {
			t.Fatalf("parseAlbumResponse(%s) returned no error", data)
		}
	}
}

func TestHasMusicVideo(t *testing.T) {
	nav := func(videoType string) map[string]any {
		return map[string]any{
			"watchEndpoint": map[string]any{
				"watchEndpointMusicSupportedConfigs": map[string]any{
					"watchEndpointMusicConfig": map[string]any{"musicVideoType": videoType},
				},
			},
		}
	}
	if !hasMusicVideo(nav("MUSIC_VIDEO_TYPE_OMV")) {
		t.Fatal("OMV should be a video")
	}
	if hasMusicVideo(nav("MUSIC_VIDEO_TYPE_ATV")) {
		t.Fatal("ATV should be audio only")
	}
	if hasMusicVideo(nil) {
		t.Fatal("nil navigation should not be a video")
	}
}

// TestParseResponsiveCardReadsAPodcastShow: a show in a card shelf is a show,
// not a playlist.
func TestParseResponsiveCardReadsAPodcastShow(t *testing.T) {
	r := map[string]any{
		"flexColumns": []any{
			map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{"text": map[string]any{"runs": []any{map[string]any{"text": "某播客"}}}}},
		},
		"navigationEndpoint": map[string]any{
			"browseEndpoint": map[string]any{"browseId": "MPSPPLshow1"},
		},
	}
	item := parseResponsiveAsCard(r)
	if item.Type != "podcast" || item.ID != "MPSPPLshow1" {
		t.Fatalf("item = %+v, want a podcast show", item)
	}
}

func TestBrowseGuideSkipsUpgradeAndNavEntries(t *testing.T) {
	raw := `{
		"items": [
			{
				"guideSectionRenderer": {
					"items": [
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "首页"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "FEmusic_home"}},
								"isPrimary": true
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "探索"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "FEmusic_explore"}},
								"isPrimary": true
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "媒体库"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "FEmusic_library_landing"}},
								"isPrimary": true
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "升级"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "SPunlimited"}}
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "Samples"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "FEmusic_samples"}}
							}
						}
					]
				}
			},
			{
				"guideSectionRenderer": {
					"items": [
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "赞过的音乐"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "VLLM"}}
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "1987-2006"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "VLPL123456"}}
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "新歌合辑"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "VLRDCLAK5uy_test"}}
							}
						},
						{
							"guideEntryRenderer": {
								"formattedTitle": {"runs": [{"text": "稍后再听"}]},
								"navigationEndpoint": {"browseEndpoint": {"browseId": "VLSE"}}
							}
						}
					]
				}
			}
		]
	}`

	c := NewClient()
	c.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(raw)),
		}, nil
	})}

	got, err := c.BrowseGuide(t.Context())
	if err != nil {
		t.Fatalf("BrowseGuide: %v", err)
	}
	wantIDs := []string{"VLLM", "VLPL123456", "VLRDCLAK5uy_test", "VLSE"}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %d playlists (%+v), want %v", len(got), got, wantIDs)
	}
	for i, want := range wantIDs {
		if got[i].ID != want {
			t.Fatalf("got[%d].ID = %q, want %q", i, got[i].ID, want)
		}
	}
}

// TestParseResponsiveCardKeepsLinkedArtists: a shelf card carries the artist
// names its subtitle links, so clicking the name can open the artist.
func TestParseResponsiveCardKeepsLinkedArtists(t *testing.T) {
	runOf := func(text string, browseID string) map[string]any {
		m := map[string]any{"text": text}
		if browseID != "" {
			m["navigationEndpoint"] = map[string]any{"browseEndpoint": map[string]any{"browseId": browseID}}
		}
		return m
	}
	r := map[string]any{
		"flexColumns": []any{
			map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{"text": map[string]any{"runs": []any{runOf("成熟味歌单", "")}}}},
			map[string]any{"musicResponsiveListItemFlexColumnRenderer": map[string]any{"text": map[string]any{"runs": []any{
				runOf("HaHa Lin", "UChahalin"), runOf(" • ", ""), runOf("28万次观看", ""),
			}}}},
		},
		"navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": "VLmature"}},
	}
	item := parseResponsiveAsCard(r)
	if item.Subtitle != "HaHa Lin • 28万次观看" {
		t.Fatalf("subtitle = %q", item.Subtitle)
	}
	if len(item.Artists) != 1 || item.Artists[0].ID != "UChahalin" || item.Artists[0].Name != "HaHa Lin" {
		t.Fatalf("artists = %+v, want the linked name", item.Artists)
	}
}

// TestParseTwoRowItemKeepsLinkedArtist: a two-row card (an artist's albums,
// a library shelf) names the artist its subtitle links.
func TestParseTwoRowItemKeepsLinkedArtist(t *testing.T) {
	r := map[string]any{
		"title": map[string]any{"runs": []any{map[string]any{"text": "叶惠美"}}},
		"subtitle": map[string]any{"runs": []any{
			map[string]any{
				"text": "周杰伦",
				"navigationEndpoint": map[string]any{
					"browseEndpoint": map[string]any{"browseId": "UCjay"},
				},
			},
			map[string]any{"text": " • "},
			map[string]any{"text": "2003"},
		}},
		"navigationEndpoint": map[string]any{
			"browseEndpoint": map[string]any{"browseId": "MPREb_yehuimei"},
		},
	}
	item := parseTwoRowItem(r)
	if item.Type != "album" || item.ID != "MPREb_yehuimei" {
		t.Fatalf("item = %+v, want the album", item)
	}
	if len(item.Artists) != 1 || item.Artists[0].ID != "UCjay" || item.Artists[0].Name != "周杰伦" {
		t.Fatalf("artists = %+v, want the linked name", item.Artists)
	}
}

// A playlist response names the entry to remove when the song is there more
// than once. The entry is in playlistItemData, or in the edit menu when the
// response leaves it out.
func TestPlaylistTrackKeepsItsSetVideoID(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "playlist item data",
			raw: `{
				"flexColumns": [{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "晴天"}]}}}],
				"playlistItemData": {"videoId": "vid1", "playlistSetVideoId": "from-data"}
			}`,
			want: "from-data",
		},
		{
			name: "edit menu",
			raw: `{
				"flexColumns": [{"musicResponsiveListItemFlexColumnRenderer": {"text": {"runs": [{"text": "晴天"}]}}}],
				"playlistItemData": {"videoId": "vid1"},
				"menu": {"menuRenderer": {"items": [{"menuServiceItemRenderer": {"serviceEndpoint": {
					"playlistEditEndpoint": {"actions": [{
						"action": "ACTION_REMOVE_VIDEO", "removedVideoId": "vid1", "setVideoId": "from-menu"
					}]}
				}}}]}}
			}`,
			want: "from-menu",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r map[string]any
			if err := json.Unmarshal([]byte(tc.raw), &r); err != nil {
				t.Fatal(err)
			}
			got := parseTrackFromListItem(r)
			if got.ID != "vid1" || got.SetVideoID != tc.want {
				t.Fatalf("track = id %q setVideoId %q, want vid1 %q", got.ID, got.SetVideoID, tc.want)
			}
		})
	}
}

// Newer playlist headers name the creator in the facepile; their subtitle is
// the kind and year, once mistaken for the author.
func TestBrowsePlaylistReadsFacepileOwner(t *testing.T) {
	pl := browsePlaylistAt(t, "VLPL28dD80NI9so-UNw7kZf2Gca47EMTeclH", `{
		"header": {
			"title": {"runs": [{"text": "成熟味歌單"}]},
			"facepile": {
				"avatarStackViewModel": {
					"text": {"content": "HaHa Lin"},
					"rendererContext": {
						"accessibilityContext": {"label": "HaHa Lin"},
						"commandContext": {
							"onTap": {
								"innertubeCommand": {
									"browseEndpoint": {
										"browseId": "UC_FhrbV8zQBrnezFLYzEssw",
										"browseEndpointContextSupportedConfigs": {
											"browseEndpointContextMusicConfig": {
												"pageType": "MUSIC_PAGE_TYPE_USER_CHANNEL"
											}
										}
									}
								}
							}
						}
					}
				}
			},
			"subtitle": {"runs": [{"text": "播放列表"}, {"text": " • "}, {"text": "2022"}]},
			"secondSubtitle": {"runs": [
				{"text": "28万次观看"}, {"text": " • "}, {"text": "31 首曲目"}, {"text": " • "}, {"text": "2小时9分钟"}
			]}
		},
		"contents": {"singleColumnBrowseResultsRenderer": {"tabs": [{"tabRenderer": {"content": {
			"sectionListRenderer": {"contents": [{"musicPlaylistShelfRenderer": {"contents": []}}]}
		}}}]}}
	}`)

	if pl.Title != "成熟味歌單" || pl.Subtitle != "播放列表 • 2022" || pl.Author != "HaHa Lin" || pl.AuthorID != "UC_FhrbV8zQBrnezFLYzEssw" {
		t.Fatalf("playlist = %q (%q) by %q (%q)", pl.Title, pl.Subtitle, pl.Author, pl.AuthorID)
	}
	if pl.TrackCount != 31 {
		t.Fatalf("TrackCount = %d, want 31", pl.TrackCount)
	}
}

func TestBrowsePlaylistDoesNotUseSubtitleAsAuthor(t *testing.T) {
	pl := browsePlaylistAt(t, "VLPLnoowner", `{
		"header": {
			"title": {"runs": [{"text": "成熟味歌單"}]},
			"subtitle": {"runs": [{"text": "播放列表"}, {"text": " • "}, {"text": "2022"}]}
		},
		"contents": {"singleColumnBrowseResultsRenderer": {"tabs": [{"tabRenderer": {"content": {
			"sectionListRenderer": {"contents": [{"musicPlaylistShelfRenderer": {"contents": []}}]}
		}}}]}}
	}`)

	if pl.Subtitle != "播放列表 • 2022" || pl.Author != "" || pl.AuthorID != "" {
		t.Fatalf("subtitle = %q, author = %q (%q)", pl.Subtitle, pl.Author, pl.AuthorID)
	}
}

// The home header's chip cloud names the categories the feed can be filtered
// by, and marks which one is on.
func TestParseHomeChips(t *testing.T) {
	raw := []byte(`{
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"header": {
									"chipCloudRenderer": {
										"chips": [
											{"chipCloudChipRenderer": {
												"text": {"runs": [{"text": "播客"}]},
												"navigationEndpoint": {"browseEndpoint": {"params": "chip-podcast"}},
												"onDeselectedCommand": {"browseEndpoint": {"params": "home-base"}},
												"isSelected": false
											}},
											{"chipCloudChipRenderer": {
												"text": {"runs": [{"text": "健身"}]},
												"navigationEndpoint": {"browseEndpoint": {"params": "chip-gym"}},
												"onDeselectedCommand": {"browseEndpoint": {"params": "home-base"}},
												"isSelected": true
											}}
										]
									}
								},
								"contents": []
							}
						}
					}
				}]
			}
		}
	}`)
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	chips := parseHomeChips(root)
	if len(chips) != 2 {
		t.Fatalf("chips = %+v, want 2", chips)
	}
	if chips[0].Title != "播客" || chips[0].Params != "chip-podcast" || chips[0].DeselectParams != "home-base" || chips[0].Selected {
		t.Fatalf("first chip = %+v", chips[0])
	}
	if chips[1].Title != "健身" || chips[1].Params != "chip-gym" || !chips[1].Selected {
		t.Fatalf("second chip = %+v", chips[1])
	}
}

// A podcast chip's shelves hold podcast episodes as multi-row items, rather
// than cards, and must still be parsed.
func TestParseHomePodcastRows(t *testing.T) {
	raw := []byte(`{
		"contents": {
			"singleColumnBrowseResultsRenderer": {
				"tabs": [{
					"tabRenderer": {
						"content": {
							"sectionListRenderer": {
								"contents": [{
									"musicCarouselShelfRenderer": {
										"header": {"musicCarouselShelfBasicHeaderRenderer": {"title": {"runs": [{"text": "技术"}]}}},
										"contents": [{
											"musicMultiRowListItemRenderer": {
												"title": {"runs": [{"text": "一档技术播客"}]},
												"secondTitle": {"runs": [{"text": "播客 • 45分钟"}]},
												"onTap": {"watchEndpoint": {"videoId": "ep-1"}}
											}
										}]
									}
								}]
							}
						}
					}
				}]
			}
		}
	}`)
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	sections := parseSections(root)
	if len(sections) != 1 || sections[0].Title != "技术" || len(sections[0].Items) != 1 {
		t.Fatalf("sections = %+v, want 技术 with one episode", sections)
	}
	item := sections[0].Items[0]
	if item.ID != "ep-1" || item.Title != "一档技术播客" || item.Type != "track" {
		t.Fatalf("podcast item = %+v", item)
	}
}
