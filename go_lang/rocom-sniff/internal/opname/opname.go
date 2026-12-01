// Package opname 维护 ZONE_* 应用层操作码到可读名称的映射。
// 数值表为运行时从原程序还原的真实映射。
package opname

import "fmt"

// ZONE 应用层操作码(真实值)。
const (
	OpZoneLoginReq                             uint16 = 0x0101
	OpZoneLoginRsp                             uint16 = 0x0102
	OpZoneSceneMoveReq                         uint16 = 0x0133
	OpZoneSceneNpcNextActReq                   uint16 = 0x0137
	OpZoneSceneHeartbeatResultNty              uint16 = 0x013f
	OpZoneSceneClientEnterSceneFinishNtyAck    uint16 = 0x014a
	OpZoneEnterSceneRsp                        uint16 = 0x0152
	OpZoneSceneTeleportNotify                  uint16 = 0x015c
	OpZonePlayerSyncNotify                     uint16 = 0x0160
	OpZoneUseBagItemRsp                        uint16 = 0x0164
	OpZonePetEvoluteRsp                        uint16 = 0x01ae
	OpZonePetFreeRsp                           uint16 = 0x01c5
	OpZoneSceneEndThrowRsp                     uint16 = 0x0203
	OpZoneGoodsRewardNotify                    uint16 = 0x0243
	OpZoneShopBuyItemRsp                       uint16 = 0x0262
	OpZoneSceneNpcPendantInteractReq           uint16 = 0x0272
	OpZoneSceneNpcPendantInteractRsp           uint16 = 0x0273
	OpZoneStopHatchRsp                         uint16 = 0x0300
	OpZoneCrackEggReq                          uint16 = 0x030b
	OpZoneCrackEggRsp                          uint16 = 0x030c
	OpZoneGetAllHatchStatusReq                 uint16 = 0x0311
	OpZoneGetAllHatchStatusRsp                 uint16 = 0x0312
	OpZoneSceneTeamBattleInfoQueryRsp          uint16 = 0x0338
	OpZoneSceneQueryBossNpcInfoRsp             uint16 = 0x0375
	OpZoneSceneSpecFlowerSeedInfoNty           uint16 = 0x0376
	OpZoneScenePlayerVisitInfoSyncNotify       uint16 = 0x039d
	OpZoneUpdatePetCollectTagRsp               uint16 = 0x0403
	OpZoneScenePlayActsBatchNotify             uint16 = 0x0413
	OpZoneScenePlayActsNotify                  uint16 = 0x0414
	OpZoneBattleFinishNotify                   uint16 = 0x132c
	OpZoneGetBagItemInfoByPageRsp              uint16 = 0x1344
	OpZoneGetPetInfoByPageReq                  uint16 = 0x1345
	OpZoneGetPetInfoByPageRsp                  uint16 = 0x1346
	OpZonePetMedalCommonRsp                    uint16 = 0x141e
	OpZoneSceneClientCaveStateNotify           uint16 = 0x1505
	OpZoneTogetherCatchPetForGiftingRsp        uint16 = 0x1808
	OpZoneSceneClientCaveStateReq              uint16 = 0x1838
	OpZonePetBoxUnlockRsp                      uint16 = 0x1883
	OpZonePetBoxChangePetRsp                   uint16 = 0x1888
	OpZonePetBoxSettingUpRsp                   uint16 = 0x1891
	OpZonePetBoxSetMarkTypeRsp                 uint16 = 0x1893
	OpZoneSceneThrowCatchFinishRsp             uint16 = 0x1983
)

// Table 是操作码 → 名称的映射表。
var Table = map[uint16]string{
	OpZoneLoginReq:                          "ZONE_LOGIN_REQ",
	OpZoneLoginRsp:                          "ZONE_LOGIN_RSP",
	OpZoneSceneMoveReq:                      "ZONE_SCENE_MOVE_REQ",
	OpZoneSceneNpcNextActReq:                "ZONE_SCENE_NPC_NEXT_ACT_REQ",
	OpZoneSceneHeartbeatResultNty:           "ZONE_SCENE_HEARTBEAT_RESULT_NTY",
	OpZoneSceneClientEnterSceneFinishNtyAck: "ZONE_SCENE_CLIENT_ENTER_SCENE_FINISH_NTY_ACK",
	OpZoneEnterSceneRsp:                     "ZONE_ENTER_SCENE_RSP",
	OpZoneSceneTeleportNotify:               "ZONE_SCENE_TELEPORT_NOTIFY",
	OpZonePlayerSyncNotify:                  "ZONE_PLAYER_SYNC_NOTIFY",
	OpZoneUseBagItemRsp:                     "ZONE_USE_BAG_ITEM_RSP",
	OpZonePetEvoluteRsp:                     "ZONE_PET_EVOLUTE_RSP",
	OpZonePetFreeRsp:                        "ZONE_PET_FREE_RSP",
	OpZoneSceneEndThrowRsp:                  "ZONE_SCENE_END_THROW_RSP",
	OpZoneGoodsRewardNotify:                 "ZONE_GOODS_REWARD_NOTIFY",
	OpZoneShopBuyItemRsp:                    "ZONE_SHOP_BUY_ITEM_RSP",
	OpZoneSceneNpcPendantInteractReq:        "ZONE_SCENE_NPC_PENDANT_INTERACT_REQ",
	OpZoneSceneNpcPendantInteractRsp:        "ZONE_SCENE_NPC_PENDANT_INTERACT_RSP",
	OpZoneStopHatchRsp:                      "ZONE_STOP_HATCH_RSP",
	OpZoneCrackEggReq:                       "ZONE_CRACK_EGG_REQ",
	OpZoneCrackEggRsp:                       "ZONE_CRACK_EGG_RSP",
	OpZoneGetAllHatchStatusReq:              "ZONE_GET_ALL_HATCH_STATUS_REQ",
	OpZoneGetAllHatchStatusRsp:              "ZONE_GET_ALL_HATCH_STATUS_RSP",
	OpZoneSceneTeamBattleInfoQueryRsp:       "ZONE_SCENE_TEAM_BATTLE_INFO_QUERY_RSP",
	OpZoneSceneQueryBossNpcInfoRsp:          "ZONE_SCENE_QUERY_BOSS_NPC_INFO_RSP",
	OpZoneSceneSpecFlowerSeedInfoNty:        "ZONE_SCENE_SPEC_FLOWER_SEED_INFO_NTY",
	OpZoneScenePlayerVisitInfoSyncNotify:    "ZONE_SCENE_PLAYER_VISIT_INFO_SYNC_NOTIFY",
	OpZoneUpdatePetCollectTagRsp:            "ZONE_UPDATE_PET_COLLECT_TAG_RSP",
	OpZoneScenePlayActsBatchNotify:          "ZONE_SCENE_PLAY_ACTS_BATCH_NOTIFY",
	OpZoneScenePlayActsNotify:               "ZONE_SCENE_PLAY_ACTS_NOTIFY",
	OpZoneBattleFinishNotify:                "ZONE_BATTLE_FINISH_NOTIFY",
	OpZoneGetBagItemInfoByPageRsp:           "ZONE_GET_BAG_ITEM_INFO_BY_PAGE_RSP",
	OpZoneGetPetInfoByPageReq:               "ZONE_GET_PET_INFO_BY_PAGE_REQ",
	OpZoneGetPetInfoByPageRsp:               "ZONE_GET_PET_INFO_BY_PAGE_RSP",
	OpZonePetMedalCommonRsp:                 "ZONE_PET_MEDAL_COMMON_RSP",
	OpZoneSceneClientCaveStateNotify:        "ZONE_SCENE_CLIENT_CAVE_STATE_NOTIFY",
	OpZoneTogetherCatchPetForGiftingRsp:     "ZONE_TOGETHER_CATCH_PET_FOR_GIFTING_RSP",
	OpZoneSceneClientCaveStateReq:           "ZONE_SCENE_CLIENT_CAVE_STATE_REQ",
	OpZonePetBoxUnlockRsp:                   "ZONE_PET_BOX_UNLOCK_RSP",
	OpZonePetBoxChangePetRsp:                "ZONE_PET_BOX_CHANGE_PET_RSP",
	OpZonePetBoxSettingUpRsp:                "ZONE_PET_BOX_SETTING_UP_RSP",
	OpZonePetBoxSetMarkTypeRsp:              "ZONE_PET_BOX_SET_MARK_TYPE_RSP",
	OpZoneSceneThrowCatchFinishRsp:          "ZONE_SCENE_THROW_CATCH_FINISH_RSP",
}

// Lookup 返回操作码名称;未知操作码返回十六进制形式。
func Lookup(op uint16) string {
	if s, ok := Table[op]; ok {
		return s
	}
	return fmt.Sprintf("0x%04x", op)
}
