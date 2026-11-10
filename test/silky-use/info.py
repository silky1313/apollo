import http.cookiejar
import json
import os
import re
import unittest
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode, unquote, urlsplit
from urllib.request import HTTPCookieProcessor, Request, build_opener


BASE_URL = os.getenv("APOLLO_BASE_URL", "http://localhost:8080").rstrip("/")
USERNAME = os.getenv("APOLLO_USERNAME", "apollo_info_test")
PASSWORD = os.getenv("APOLLO_PASSWORD", "password123")
VIDEO_COLLECTION = os.getenv("APOLLO_COLLECTION")
VIDEO_PATH = os.getenv("APOLLO_VIDEO_PATH")
MEDIA_FILE = os.getenv("APOLLO_MEDIA_FILE")


@dataclass
class Response:
    status: int
    headers: object
    body: bytes

    def json(self):
        return json.loads(self.body)


class Client:
    def __init__(self):
        self.opener = build_opener(HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def request(self, method, path, body=None):
        data = None
        headers = {"Accept": "application/json"}
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode()
            headers["Content-Type"] = "application/json"
        request = Request(BASE_URL + path, data=data, headers=headers, method=method)
        try:
            with self.opener.open(request, timeout=180) as response:
                return Response(response.status, response.headers, response.read())
        except HTTPError as error:
            response = Response(error.code, error.headers, error.read())
            error.close()
            return response

    def get(self, path):
        return self.request("GET", path)

    def post(self, path, body):
        return self.request("POST", path, body)


class MediaInfoAPITest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.client = Client()
        credentials = {"username": USERNAME, "password": PASSWORD}
        response = cls.client.post("/api/auth/register", credentials)
        if response.status == 409:
            response = cls.client.post("/api/auth/login", credentials)
        if response.status != 200:
            raise AssertionError(
                f"登录失败: status={response.status}, body={response.body.decode(errors='replace')}"
            )

        cls.collection = VIDEO_COLLECTION
        cls.video_path = VIDEO_PATH
        if not cls.collection or not cls.video_path:
            cls.collection, cls.video_path = cls.discover_video()
        cls.info_path = "/api/videos/playback/info?" + urlencode(
            {"collection": cls.collection, "path": cls.video_path}
        )

    @classmethod
    def discover_video(cls):
        response = cls.client.get("/api/videos/collections")
        if response.status != 200:
            raise AssertionError(f"获取片库失败: {response.status} {response.body!r}")
        collections = response.json()
        if not collections:
            raise AssertionError("没有可用于测试的 Video Collection")

        collection = collections[0]["name"]
        directories = [""]
        while directories:
            directory = directories.pop(0)
            response = cls.client.get(
                "/api/videos?"
                + urlencode({"collection": collection, "path": directory})
            )
            if response.status != 200:
                raise AssertionError(
                    f"扫描片库失败: status={response.status}, body={response.body!r}"
                )
            for item in response.json():
                if item["isDir"]:
                    directories.append(item["path"].rstrip("/"))
                elif Path(item["path"]).suffix.lower() in {
                    ".mp4",
                    ".mkv",
                    ".avi",
                    ".webm",
                    ".flv",
                    ".mov",
                }:
                    return collection, item["path"]
        raise AssertionError(f"片库 {collection!r} 中没有支持的视频")

    def assert_error(self, response, status, code):
        self.assertEqual(
            response.status,
            status,
            response.body.decode(errors="replace"),
        )
        self.assertEqual(response.json()["code"], code)

    def assert_media_info(self, response):
        self.assertEqual(
            response.status,
            200,
            response.body.decode(errors="replace"),
        )
        self.assertEqual(response.headers.get("Cache-Control"), "no-store")
        body = response.json()
        required = {
            "collection",
            "path",
            "sha",
            "extension",
            "mimeCodec",
            "size",
            "duration",
            "container",
            "versions",
            "videos",
            "audios",
            "subtitles",
            "fonts",
            "chapters",
        }
        self.assertTrue(required.issubset(body), body)
        self.assertEqual(body["collection"], self.collection)
        self.assertEqual(body["path"], self.video_path)
        self.assertRegex(body["sha"], re.compile(r"^[0-9a-f]{40}$"))
        self.assertEqual(body["extension"].lower(), Path(self.video_path).suffix[1:].lower())
        self.assertGreater(body["size"], 0)
        self.assertGreaterEqual(body["duration"], 0)
        self.assertEqual(body["versions"]["info"], 1)
        self.assertIsInstance(body["videos"], list)
        self.assertGreater(len(body["videos"]), 0)
        self.assertIsInstance(body["audios"], list)
        self.assertIsInstance(body["subtitles"], list)
        self.assertIsInstance(body["fonts"], list)
        self.assertIsInstance(body["chapters"], list)
        self.assertEqual(
            [item["index"] for item in body["videos"]],
            list(range(len(body["videos"]))),
        )
        self.assertEqual(
            [item["index"] for item in body["audios"]],
            list(range(len(body["audios"]))),
        )
        for subtitle in body["subtitles"]:
            self.assertIsNone(subtitle["path"])
        return body

    def test_01_requires_authentication(self):
        response = Client().get(
            "/api/videos/playback/info?"
            + urlencode({"collection": "x", "path": "x.mp4"})
        )
        self.assert_error(response, 401, "auth.unauthorized")

    def test_02_validates_required_query(self):
        paths = [
            "/api/videos/playback/info",
            "/api/videos/playback/info?" + urlencode({"collection": self.collection}),
            "/api/videos/playback/info?" + urlencode({"path": self.video_path}),
        ]
        for path in paths:
            with self.subTest(path=path):
                self.assert_error(
                    self.client.get(path),
                    400,
                    "common.invalid_params",
                )

    def test_03_returns_missing_collection(self):
        response = self.client.get(
            "/api/videos/playback/info?"
            + urlencode(
                {
                    "collection": "__apollo_missing_collection__",
                    "path": self.video_path,
                }
            )
        )
        self.assert_error(response, 404, "video_collection.not_found")

    def test_04_rejects_invalid_media_paths(self):
        for path in ("../outside.mp4", "missing.mp4", "not-video.txt"):
            with self.subTest(path=path):
                response = self.client.get(
                    "/api/videos/playback/info?"
                    + urlencode({"collection": self.collection, "path": path})
                )
                self.assert_error(response, 500, "common.internal")

    def test_05_returns_stable_media_info(self):
        first = self.assert_media_info(self.client.get(self.info_path))
        second = self.assert_media_info(self.client.get(self.info_path))
        for field in (
            "collection",
            "path",
            "sha",
            "extension",
            "mimeCodec",
            "size",
            "duration",
            "container",
            "videos",
            "audios",
            "subtitles",
            "fonts",
            "chapters",
        ):
            self.assertEqual(second[field], first[field], field)

    def test_06_supports_concurrent_requests(self):
        with ThreadPoolExecutor(max_workers=4) as executor:
            responses = list(
                executor.map(lambda _: self.client.get(self.info_path), range(4))
            )
        bodies = [self.assert_media_info(response) for response in responses]
        self.assertEqual(len({body["sha"] for body in bodies}), 1)

    @unittest.skipUnless(
        MEDIA_FILE,
        "设置 APOLLO_MEDIA_FILE 后测试外挂字幕动态增删",
    )
    def test_07_refreshes_external_subtitles(self):
        source = Path(MEDIA_FILE).resolve()
        self.assertTrue(source.is_file(), source)
        subtitle = source.with_name(source.stem + ".zh-CN.forced.srt")
        created = not subtitle.exists()
        if created:
            subtitle.write_text(
                "1\n00:00:00,000 --> 00:00:01,000\nApollo\n",
                encoding="utf-8",
            )
        try:
            body = self.assert_media_info(self.client.get(self.info_path))
            matched = [
                item
                for item in body["subtitles"]
                if item["isExternal"]
                and item["link"]
                and unquote(urlsplit(item["link"]).path).endswith(
                    "/ext-" + subtitle.name
                )
            ]
            self.assertEqual(len(matched), 1, body["subtitles"])
            self.assertIsNone(matched[0]["index"])
            self.assertIsNone(matched[0]["path"])
            self.assertEqual(matched[0]["language"], "zh-CN")
            self.assertTrue(matched[0]["isForced"])
        finally:
            if created:
                subtitle.unlink(missing_ok=True)

        if created:
            body = self.assert_media_info(self.client.get(self.info_path))
            self.assertFalse(
                any(
                    item["link"]
                    and subtitle.name in unquote(urlsplit(item["link"]).path)
                    for item in body["subtitles"]
                ),
                body["subtitles"],
            )


if __name__ == "__main__":
    unittest.main(verbosity=2)
