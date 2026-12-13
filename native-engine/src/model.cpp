#include "model.h"
#include "json.h"
#include <algorithm>
#include <stdexcept>

namespace pkv {
namespace {

struct PropInfo {
  const char *name;
  double fallback;
};
constexpr PropInfo prop_info[PropCount] = {
    {"x", 0}, {"y", 0}, {"scale", 100}, {"rotation", 0}, {"opacity", 100}, {"anchorX", 50}, {"anchorY", 50},
    {"cropL", 0}, {"cropT", 0}, {"cropR", 0}, {"cropB", 0}, {"exposure", 0}, {"brightness", 0}, {"contrast", 0},
    {"saturation", 0}, {"temperature", 0}, {"highlights", 0}, {"shadows", 0}, {"volume", 100}, {"fadeInUs", 0},
    {"fadeOutUs", 0}, {"maskSize", 70}, {"maskFeather", 20}};

Rational ratio(const Json &j, Rational fallback) {
  if (j.type != Json::Object) return fallback;
  Rational r{j["num"].integer(), j["den"].integer()};
  if (r.num <= 0 || r.den <= 0) throw std::runtime_error("invalid ratio in job");
  return r;
}

void reject_unknown(const Json &object) {
  for (auto &[name, value] : object.object)
    if (std::none_of(std::begin(prop_info), std::end(prop_info), [&](auto &p) { return name == p.name; }))
      throw std::runtime_error("the engine does not support property " + name);
}

Clip parse_clip(const Json &j, const std::vector<Asset> &assets) {
  Clip c;
  c.id = j["id"].str();
  c.start = j["startUs"].integer();
  c.source_start = j["sourceStartUs"].integer();
  c.duration = j["durationUs"].integer();
  c.speed = ratio(j["speed"], {1, 1});
  c.mask = j["mask"].str();
  if (c.duration <= 0) throw std::runtime_error("clip " + c.id + " has no duration");
  if (auto &id = j["assetId"].str(); !id.empty()) {
    auto a = std::find_if(assets.begin(), assets.end(), [&](auto &a) { return a.id == id; });
    if (a == assets.end()) throw std::runtime_error("clip " + c.id + " uses an unknown asset");
    c.asset = &*a;
  }
  for (auto &e : j["effects"].array) c.effects.push_back(e.str());
  if (auto &t = j["transition"]; t.type == Json::Object) {
    c.transition = t["type"].str();
    c.transition_us = std::min(t["durationUs"].integer(), c.duration);
  }
  reject_unknown(j["props"]);
  reject_unknown(j["keys"]);
  for (int p = 0; p < PropCount; p++) {
    c.props[p] = j["props"][prop_info[p].name].num(prop_info[p].fallback);
    for (auto &k : j["keys"][prop_info[p].name].array) c.keys[p].push_back({k["atUs"].integer(), k["value"].num(), k["ease"].str()});
  }
  if (auto &t = j["text"]; t.type == Json::Object)
    c.text = Text{t["content"].str(), t["color"].str(), t["align"].str(), t["animation"].str(), t["size"].num(9),
                  t["letterSpacing"].num(), int(t["weight"].integer(600)), t["background"].flag()};
  return c;
}

} // namespace

int64_t mul_div(int64_t v, int64_t num, int64_t den, bool round) {
  __int128 n = __int128(v) * num + (round ? den / 2 : 0);
  __int128 q = n / den;
  if (n % den < 0) q--;
  return int64_t(q);
}

bool Clip::has(std::string_view effect) const { return std::find(effects.begin(), effects.end(), effect) != effects.end(); }

double Clip::at(Prop p, int64_t local) const {
  auto &k = keys[p];
  if (k.empty()) return props[p];
  if (local <= k.front().at) return k.front().value;
  if (local >= k.back().at) return k.back().value;
  auto b = std::upper_bound(k.begin(), k.end(), local, [](int64_t t, const Key &key) { return t < key.at; });
  auto a = b - 1;
  double t = double(local - a->at) / double(b->at - a->at);
  if (a->ease == "hold") t = 0;
  else if (a->ease == "in") t = t * t;
  else if (a->ease == "out") t = t * (2 - t);
  else if (a->ease != "linear") t = t * t * (3 - 2 * t);
  return a->value + (b->value - a->value) * t;
}

int64_t Clip::source_time(int64_t local) const { return source_start + mul_div(local, speed.num, speed.den); }

int64_t Job::frame_time(int64_t n) const { return start + mul_div(n, fps.den * 1'000'000, fps.num, true); }

Job parse_job(std::string_view text) {
  Json j = parse_json(text);
  if (j["version"].integer() != 1) throw std::runtime_error("unsupported job version");
  Job job;
  job.output = j["output"].str();
  job.mode = j["mode"].str();
  job.renderer = j["renderer"].str();
  if (job.renderer.empty()) job.renderer = "auto";
  job.width = int(j["width"].integer());
  job.height = int(j["height"].integer());
  job.fps = ratio(j["fps"], {30, 1});
  job.start = j["startUs"].integer();
  job.frames = j["frames"].integer();
  job.video_bitrate = j["videoBitrate"].integer();
  job.audio_bitrate = j["audioBitrate"].integer();
  if (job.output.empty() || (job.mode != "video" && job.mode != "frame")) throw std::runtime_error("the job has no output");
  if (job.width < 16 || job.height < 16 || job.width > 8192 || job.height > 8192 || job.width % 2 || job.height % 2)
    throw std::runtime_error("unsupported output size");
  if (job.renderer != "auto" && job.renderer != "cpu" && job.renderer != "d3d11") throw std::runtime_error("unknown renderer " + job.renderer);
  if (job.frames <= 0) throw std::runtime_error("the job has no frames");
  for (auto &e : j["encoders"].array) job.encoders.push_back(e.str());
  for (auto &a : j["assets"].array) job.assets.push_back({a["id"].str(), a["kind"].str(), a["path"].str(), a["hasAudio"].flag()});
  for (auto &t : j["tracks"].array) {
    Track track{t["kind"].str(), t["hidden"].flag(), t["audible"].flag(), {}};
    for (auto &c : t["clips"].array) track.clips.push_back(parse_clip(c, job.assets));
    std::stable_sort(track.clips.begin(), track.clips.end(), [](auto &a, auto &b) { return a.start < b.start; });
    job.tracks.push_back(std::move(track));
  }
  return job;
}

} // namespace pkv
