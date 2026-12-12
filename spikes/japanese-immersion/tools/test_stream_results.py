"""Negative cases for the native evidence reconciliation."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from stream_results import summarize

class ReconcileTest(unittest.TestCase):
    def setUp(self):
        self.tmp = TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path = Path(self.tmp.name)
        self.publisher = [{"event":"ready","mode":"normal","rate":2,"count":4}]
        self.publisher.extend({"event":"send","id":i,"atUs":500000*i,"connection":1} for i in range(1,5))
        self.publisher.append({"event":"closed","atUs":1813000000,"connection":1})
        self.app = [{"event":"process","atUs":0,"rssKiB":10000,"cpuPercent":0},
                    {"event":"process","atUs":5000000,"rssKiB":10100,"cpuPercent":.4},
                    {"event":"app-exited","atUs":1813000010,"status":0}]
        self.native = dict(ok=True,stage="done",startUs=0,nowUs=1804000000,
                           context={"counts":dict(received=4,committed=4,duplicate=0,rejected=0,dropped=0,
                                                  evicted=0,merged=0,peak=1,attempts=1,connections=1)},
                           painted=[dict(id=i,seq=i,receivedUs=500000*i+100,committedUs=500000*i+8000,
                                         paintedUs=500000*i+32000) for i in range(1,5)],
                           samples=[dict(history=4,bytes=50,heapAlloc=20000,goroutines=16)],
                           snapshots=5,readerCommits=6,lineCommits=4,longTaskSupported=False,
                           width=410,height=650,reducedMotion=False)

    def run_summary(self, **options):
        for file, data in (("upstream.ndjson",self.publisher),("supervisor.ndjson",self.app)):
            (self.path/file).write_text("".join(json.dumps(row)+"\n" for row in data))
        (self.path/"native.json").write_text(json.dumps(self.native))
        return summarize(self.path, **options)

    def test_reconciles_normal_short_collection(self):
        result = self.run_summary()
        self.assertEqual(result["sent"], 4)
        self.assertTrue(result["completeStablePaintCoverage"])

    def test_short_input_cannot_pass_long_collection(self):
        with self.assertRaisesRegex(ValueError,"sustain"):
            self.run_summary(min_source_seconds=1800)

    def test_duplicate_producer_ids(self):
        self.publisher.insert(2,self.publisher[1])
        with self.assertRaisesRegex(ValueError,"duplicate producer"):
            self.run_summary()

    def test_trace_with_wrong_sequence(self):
        self.native["painted"][0]["seq"] = 123
        with self.assertRaisesRegex(ValueError,"reception sequence"):
            self.run_summary()

    def test_partial_without_explicit_diagnostic_mode(self):
        self.native["painted"].pop()
        with self.assertRaisesRegex(ValueError,"native display samples"):
            self.run_summary()
        result=self.run_summary(allow_partial_paint=True)
        self.assertFalse(result["completeStablePaintCoverage"])

    def test_no_socket_release(self):
        self.publisher.pop()
        with self.assertRaisesRegex(ValueError,"socket close"):
            self.run_summary()

    def test_early_socket_close(self):
        self.publisher[-1]["atUs"]=10_000_000
        with self.assertRaisesRegex(ValueError,"socket close at native shutdown"):
            self.run_summary()

    def test_incomplete_batched_timings(self):
        self.native["exportedPaints"]=len(self.native["painted"])
        (self.path/"painted.ndjson").write_text(json.dumps(self.native["painted"])+"\n")
        (self.path/"samples.ndjson").write_text(json.dumps(self.native["samples"][0])+"\n")
        with self.assertRaisesRegex(ValueError,"incomplete batched"):
            self.run_summary()
        (self.path/"commit-us.json").write_text("[1234]")
        with self.assertRaisesRegex(ValueError,"Go commit timing count"):
            self.run_summary()

    def test_times_outside_observation(self):
        self.native["startUs"]=2_500_000
        with self.assertRaisesRegex(ValueError,"outside the native measurement interval"):
            self.run_summary()

    def test_noncausal_timestamps_and_descending_samples(self):
        self.native["painted"][0]["receivedUs"]=100
        with self.assertRaisesRegex(ValueError,"phase timestamps"):
            self.run_summary()
        self.native["painted"][0]["receivedUs"]=500_100
        self.native["painted"].reverse()
        with self.assertRaisesRegex(ValueError,"display ordering"):
            self.run_summary()

    def test_commit_times_unequal_to_per_message_trace(self):
        self.native["exportedPaints"]=len(self.native["painted"])
        (self.path/"painted.ndjson").write_text(json.dumps(self.native["painted"])+"\n")
        (self.path/"samples.ndjson").write_text(json.dumps(self.native["samples"][0])+"\n")
        (self.path/"commit-us.json").write_text("[7900,7900,7900,7999]")
        with self.assertRaisesRegex(ValueError,"does not match the native trace"):
            self.run_summary()

    def test_resource_samples_must_cover_soak(self):
        count=3601
        self.publisher[0]["count"]=count
        self.publisher[1:-1]=[
            {"event":"send","id":i,"atUs":500000*i,"connection":1}
            for i in range(1,count+1)
        ]
        self.native["context"]["counts"].update(received=count,committed=count)
        self.native["lineCommits"]=count
        self.native["painted"]=[
            dict(id=i,seq=i,receivedUs=500000*i+100,committedUs=500000*i+8000,paintedUs=500000*i+32000)
            for i in range(1,count+1)
        ]
        self.native["samples"][0]["atUs"]=100
        with self.assertRaisesRegex(ValueError,"Go resource samples do not cover"):
            self.run_summary(min_source_seconds=1800)

    def test_checkpoint_does_not_certify_shutdown(self):
        self.native["stage"]="running"
        self.native["exportedPaints"]=len(self.native["painted"])
        (self.path/"painted.ndjson").write_text(json.dumps(self.native["painted"])+"\n")
        (self.path/"samples.ndjson").write_text(json.dumps(self.native["samples"][0])+"\n")
        self.app.pop()
        self.publisher.pop()
        result=self.run_summary(checkpoint=True)
        self.assertEqual(result["evidenceStage"],"last-periodic-checkpoint")
        self.assertFalse(result["nativeWindowCloseVerified"])
        self.assertIsNone(result["publisherSocketCloseVsAppWaitMs"])
        self.assertEqual(result["commitLatencyScope"],"stable-display-samples")
