"""opname: ZONE_* 应用层操作码到可读名称的映射。

数值表为运行时从原程序还原的真实映射。
"""
from __future__ import annotations

OpZoneLoginReq = 0x0101
OpZoneLoginRsp = 0x0102
OpZoneSceneMoveReq = 0x0133
OpZoneSceneNpcNextActReq = 0x0137
OpZoneSceneHeartbeatResultNty = 0x013F
OpZoneSceneClientEnterSceneFinishNtyAck = 0x014A
OpZoneEnterSceneRsp = 0x0152
OpZoneSceneTeleportNotify = 0x015C
OpZonePlayerSyncNotify = 0x0160
OpZoneUseBagItemRsp = 0x0164
OpZonePetEvoluteRsp = 0x01AE
OpZonePetFreeRsp = 0x01C5
OpZoneSceneEndThrowRsp = 0x0203
OpZoneGoodsRewardNotify = 0x0243
OpZoneShopBuyItemRsp = 0x0262
OpZoneSceneNpcPendantInteractReq = 0x0272
OpZoneSceneNpcPendantInteractRsp = 0x0273
OpZoneStopHatchRsp = 0x0300
OpZoneCrackEggReq = 0x030B
OpZoneCrackEggRsp = 0x030C
OpZoneGetAllHatchStatusReq = 0x0311
OpZoneGetAllHatchStatusRsp = 0x0312
OpZoneSceneTeamBattleInfoQueryRsp = 0x0338
OpZoneSceneQueryBossNpcInfoRsp = 0x0375
OpZoneSceneSpecFlowerSeedInfoNty = 0x0376
OpZoneScenePlayerVisitInfoSyncNotify = 0x039D
OpZoneUpdatePetCollectTagRsp = 0x0403
OpZoneScenePlayActsBatchNotify = 0x0413
OpZoneScenePlayActsNotify = 0x0414
OpZoneBattleFinishNotify = 0x132C
OpZoneGetBagItemInfoByPageRsp = 0x1344
OpZoneGetPetInfoByPageReq = 0x1345
OpZoneGetPetInfoByPageRsp = 0x1346
OpZonePetMedalCommonRsp = 0x141E
OpZoneSceneClientCaveStateNotify = 0x1505
OpZoneTogetherCatchPetForGiftingRsp = 0x1808
OpZoneSceneClientCaveStateReq = 0x1838
OpZonePetBoxUnlockRsp = 0x1883
OpZonePetBoxChangePetRsp = 0x1888
OpZonePetBoxSettingUpRsp = 0x1891
OpZonePetBoxSetMarkTypeRsp = 0x1893
OpZoneSceneThrowCatchFinishRsp = 0x1983

Table = {
    OpZoneLoginReq: "ZONE_LOGIN_REQ",
    OpZoneLoginRsp: "ZONE_LOGIN_RSP",
    OpZoneSceneMoveReq: "ZONE_SCENE_MOVE_REQ",
    OpZoneSceneNpcNextActReq: "ZONE_SCENE_NPC_NEXT_ACT_REQ",
    OpZoneSceneHeartbeatResultNty: "ZONE_SCENE_HEARTBEAT_RESULT_NTY",
    OpZoneSceneClientEnterSceneFinishNtyAck: "ZONE_SCENE_CLIENT_ENTER_SCENE_FINISH_NTY_ACK",
    OpZoneEnterSceneRsp: "ZONE_ENTER_SCENE_RSP",
    OpZoneSceneTeleportNotify: "ZONE_SCENE_TELEPORT_NOTIFY",
    OpZonePlayerSyncNotify: "ZONE_PLAYER_SYNC_NOTIFY",
    OpZoneUseBagItemRsp: "ZONE_USE_BAG_ITEM_RSP",
    OpZonePetEvoluteRsp: "ZONE_PET_EVOLUTE_RSP",
    OpZonePetFreeRsp: "ZONE_PET_FREE_RSP",
    OpZoneSceneEndThrowRsp: "ZONE_SCENE_END_THROW_RSP",
    OpZoneGoodsRewardNotify: "ZONE_GOODS_REWARD_NOTIFY",
    OpZoneShopBuyItemRsp: "ZONE_SHOP_BUY_ITEM_RSP",
    OpZoneSceneNpcPendantInteractReq: "ZONE_SCENE_NPC_PENDANT_INTERACT_REQ",
    OpZoneSceneNpcPendantInteractRsp: "ZONE_SCENE_NPC_PENDANT_INTERACT_RSP",
    OpZoneStopHatchRsp: "ZONE_STOP_HATCH_RSP",
    OpZoneCrackEggReq: "ZONE_CRACK_EGG_REQ",
    OpZoneCrackEggRsp: "ZONE_CRACK_EGG_RSP",
    OpZoneGetAllHatchStatusReq: "ZONE_GET_ALL_HATCH_STATUS_REQ",
    OpZoneGetAllHatchStatusRsp: "ZONE_GET_ALL_HATCH_STATUS_RSP",
    OpZoneSceneTeamBattleInfoQueryRsp: "ZONE_SCENE_TEAM_BATTLE_INFO_QUERY_RSP",
    OpZoneSceneQueryBossNpcInfoRsp: "ZONE_SCENE_QUERY_BOSS_NPC_INFO_RSP",
    OpZoneSceneSpecFlowerSeedInfoNty: "ZONE_SCENE_SPEC_FLOWER_SEED_INFO_NTY",
    OpZoneScenePlayerVisitInfoSyncNotify: "ZONE_SCENE_PLAYER_VISIT_INFO_SYNC_NOTIFY",
    OpZoneUpdatePetCollectTagRsp: "ZONE_UPDATE_PET_COLLECT_TAG_RSP",
    OpZoneScenePlayActsBatchNotify: "ZONE_SCENE_PLAY_ACTS_BATCH_NOTIFY",
    OpZoneScenePlayActsNotify: "ZONE_SCENE_PLAY_ACTS_NOTIFY",
    OpZoneBattleFinishNotify: "ZONE_BATTLE_FINISH_NOTIFY",
    OpZoneGetBagItemInfoByPageRsp: "ZONE_GET_BAG_ITEM_INFO_BY_PAGE_RSP",
    OpZoneGetPetInfoByPageReq: "ZONE_GET_PET_INFO_BY_PAGE_REQ",
    OpZoneGetPetInfoByPageRsp: "ZONE_GET_PET_INFO_BY_PAGE_RSP",
    OpZonePetMedalCommonRsp: "ZONE_PET_MEDAL_COMMON_RSP",
    OpZoneSceneClientCaveStateNotify: "ZONE_SCENE_CLIENT_CAVE_STATE_NOTIFY",
    OpZoneTogetherCatchPetForGiftingRsp: "ZONE_TOGETHER_CATCH_PET_FOR_GIFTING_RSP",
    OpZoneSceneClientCaveStateReq: "ZONE_SCENE_CLIENT_CAVE_STATE_REQ",
    OpZonePetBoxUnlockRsp: "ZONE_PET_BOX_UNLOCK_RSP",
    OpZonePetBoxChangePetRsp: "ZONE_PET_BOX_CHANGE_PET_RSP",
    OpZonePetBoxSettingUpRsp: "ZONE_PET_BOX_SETTING_UP_RSP",
    OpZonePetBoxSetMarkTypeRsp: "ZONE_PET_BOX_SET_MARK_TYPE_RSP",
    OpZoneSceneThrowCatchFinishRsp: "ZONE_SCENE_THROW_CATCH_FINISH_RSP",
}


def lookup(op: int) -> str:
    """返回操作码名称;未知操作码返回十六进制形式。"""
    s = Table.get(op)
    if s is not None:
        return s
    return f"0x{op:04x}"
