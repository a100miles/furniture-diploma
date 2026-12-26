"""Convert the TF2DeepFloorplan SavedModel to ONNX for the AI service (one-off, offline).

The service only needs onnxruntime. TensorFlow lives in a separate tools environment:

    uv venv -p 3.11 .aula/dfp/tools
    uv pip install -p .aula/dfp/tools/Scripts/python.exe tensorflow-cpu==2.15.1 tf2onnx==1.16.1 "numpy<2" "onnx<1.17" gdown
    .aula/dfp/tools/Scripts/gdown "https://drive.google.com/uc?id=1tuqUPbiZnuubPFHMQqCo1_kFNKq4hU8i" -O .aula/dfp/weights/model.zip
    (unzip into .aula/dfp/weights, giving model/store/saved_model.pb)
    .aula/dfp/tools/Scripts/python.exe ai/convert_floorplan.py

Weights: zcemycl/TF2DeepFloorplan (GPL-3.0), VGG16 backbone trained on R3D. model.zip sha256 below.
Output: .aula/dfp/floorplan.onnx with input "image" [1,512,512,3] float in 0..1, outputs
"rooms" [1,512,512,9] and "boundary" [1,512,512,3] (background, door or window, wall) logits.
"""
import hashlib
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1] / ".aula" / "dfp"
ARCHIVE_SHA256 = "7791f0d4bc4c01375a4bc409cb983d200be4b5e04e370e12d0ddc9413d2b9590"


def main(store: Path = ROOT / "weights" / "model" / "store", target: Path = ROOT / "floorplan.onnx"):
    import tensorflow as tf
    import tf2onnx

    archive = ROOT / "weights" / "model.zip"
    if archive.exists() and hashlib.sha256(archive.read_bytes()).hexdigest() != ARCHIVE_SHA256:
        sys.exit(f"{archive} does not match the expected sha256.")
    model = tf.saved_model.load(str(store))
    serve = model.signatures["serving_default"]

    @tf.function(input_signature=[tf.TensorSpec([1, 512, 512, 3], tf.float32, name="image")])
    def forward(image):
        out = serve(input_1=image)
        return {"rooms": tf.identity(out["output_1"], name="rooms"),
                "boundary": tf.identity(out["output_2"], name="boundary")}

    tf2onnx.convert.from_function(forward, input_signature=forward.input_signature, opset=17,
                                  output_path=str(target))
    print(f"Wrote {target} ({target.stat().st_size / 1e6:.1f} MB)")


if __name__ == "__main__":
    main()
