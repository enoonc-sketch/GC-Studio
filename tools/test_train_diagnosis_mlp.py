#!/usr/bin/env python3
"""Unit tests for tools/train_diagnosis_mlp.py (determinism with seed=42 & small-subset pipeline)."""

import unittest
import train_diagnosis_mlp as trainer


class TestTrainDiagnosisMLP(unittest.TestCase):
    def test_seed_42_produces_identical_onnx_bytes(self):
        X1, y1 = trainer.generate_dataset(n_per_class=20, seed=trainer.SEED)
        W1a, b1a, W2a, b2a, _, _, _ = trainer.train_mlp(X1, y1, epochs=30, seed=trainer.SEED)
        bytes_a = trainer.export_onnx(W1a, b1a, W2a, b2a)

        X2, y2 = trainer.generate_dataset(n_per_class=20, seed=trainer.SEED)
        W1b, b1b, W2b, b2b, _, _, _ = trainer.train_mlp(X2, y2, epochs=30, seed=trainer.SEED)
        bytes_b = trainer.export_onnx(W1b, b1b, W2b, b2b)

        self.assertEqual(bytes_a, bytes_b, "seed=42 must produce byte-for-byte identical model.onnx")
        self.assertLess(len(bytes_a), 64 * 1024)

    def test_small_subset_training_pipeline(self):
        X, y = trainer.generate_dataset(n_per_class=25, seed=trainer.SEED)
        W1, b1, W2, b2, holdout_acc, n_tr, n_va = trainer.train_mlp(X, y, epochs=50, seed=trainer.SEED)
        self.assertEqual(W1.shape, (trainer.INPUT_DIM, trainer.HIDDEN_DIM))
        self.assertEqual(W2.shape, (trainer.HIDDEN_DIM, trainer.NUM_CLASSES))
        self.assertGreater(n_tr, 0)
        self.assertGreater(n_va, 0)
        self.assertGreaterEqual(holdout_acc, 0.0)
        self.assertLessEqual(holdout_acc, 1.0)


if __name__ == "__main__":
    unittest.main()
