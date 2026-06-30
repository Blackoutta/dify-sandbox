import ctypes
import os
import sys
import traceback


# setup sys.excepthook
def excepthook(type, value, tb):
    sys.stderr.write("".join(traceback.format_exception(type, value, tb)))
    sys.stderr.flush()
    sys.exit(-1)


sys.excepthook = excepthook

lib = ctypes.CDLL("./python.so")
lib.DifySeccomp.argtypes = [ctypes.c_uint32, ctypes.c_uint32, ctypes.c_bool]
lib.DifySeccomp.restype = None

running_path = sys.argv[1]
if not running_path:
    exit(-1)
uid = int(sys.argv[2])
gid = int(sys.argv[3])
enable_network = sys.argv[4] == "1"

os.chdir(running_path)
os.environ.pop("GLIBC_TUNABLES", None)

with os.fdopen(4, "rb") as preload_fd:
    preload = preload_fd.read().decode("utf-8")

if preload:
    exec(compile(preload, "<fd4>", "exec"))

lib.DifySeccomp(uid, gid, enable_network)
os.environ.pop("GODEBUG", None)

with os.fdopen(3, "rb") as code_fd:
    code = code_fd.read().decode("utf-8")

exec(compile(code, "<fd3>", "exec"))
