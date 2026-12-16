DELETE FROM compose_templates WHERE code IN ('dynamic_pip_ending','ad_pip_ending') AND version=1;
UPDATE compose_templates SET schema_json='{
  "type": "object",
  "properties": {
    "start_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "正片开始秒数",
      "editable": true,
      "description": "正片选段起点。广告结束后从其插入点继续正片。"
    },
    "end_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "正片结束秒数（0为自动）",
      "auto_zero": true,
      "editable": true,
      "description": "正片选段终点，0表示自动选取。"
    },
    "max_duration_seconds": {
      "type": "number",
      "minimum": 1,
      "title": "成片时长上限（秒）",
      "maximum_from_strategy": true,
      "editable": true,
      "description": "包含广告、片尾及转场重叠的成片时长上限。"
    },
    "ad_start_min_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "广告出现最早秒数",
      "editable": false,
      "description": "广告在成片中出现的最早时间。"
    },
    "ad_start_max_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "广告出现最晚秒数",
      "editable": false,
      "description": "广告在成片中出现的最晚时间。"
    },
    "ad_pip_width": {
      "type": "number",
      "minimum": 0.1,
      "maximum": 1,
      "title": "广告画中画宽度比例",
      "editable": false,
      "description": "广告前景相对于成片宽度的比例。"
    },
    "transition_seconds": {
      "type": "number",
      "minimum": 0,
      "maximum": 1,
      "title": "段落转场时长（秒）",
      "editable": false,
      "description": "相邻段落之间的淡入淡出重叠时长。"
    },
    "ad_video_file_id": {
      "type": "integer",
      "minimum": 1,
      "resource_type": "video",
      "title": "广告视频",
      "description": "从视频库选择广告视频，以前景画中画播放；无音轨时该段静音。",
      "editable": false
    }
  },
  "required": [
    "ad_video_file_id",
    "start_seconds",
    "end_seconds",
    "max_duration_seconds",
    "ad_start_min_seconds",
    "ad_start_max_seconds",
    "ad_pip_width",
    "transition_seconds"
  ],
  "additionalProperties": false,
  "description": "正片按素材画幅播放 → 广告画中画 → 从插入点继续正片 → 配乐片尾。广告以插入点起等长正片作模糊背景，仅播放广告声音；广告无音轨时该段静音。"
}', updated_at=UTC_TIMESTAMP(6) WHERE code='ad_pip_ending' AND version=2;
