cmake_minimum_required(VERSION 3.20)
project(gc_engine VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_library(gc_engine SHARED
    src/api/version.cpp
    src/api/array.cpp
    src/models/m0.cpp
    src/models/m3.cpp
    src/peaks/m1.cpp
    src/peaks/m4.cpp
    src/detectors/m2.cpp
    src/p4.cpp
    src/tp.cpp
)

target_include_directories(gc_engine
    PUBLIC
        $<BUILD_INTERFACE:${CMAKE_CURRENT_SOURCE_DIR}/include>
        $<INSTALL_INTERFACE:include>
)

target_compile_definitions(gc_engine
    PRIVATE
        GC_ENGINE_EXPORTS
        GC_ENGINE_VERSION_STR="${PROJECT_VERSION}"
)

set_target_properties(gc_engine PROPERTIES
    PREFIX ""
    OUTPUT_NAME "gc_engine"
)

add_executable(gc_engine_spike_test
    tests/unit/array_spike_test.cpp
)
target_link_libraries(gc_engine_spike_test PRIVATE gc_engine)

add_executable(gc_engine_m0_test
    tests/unit/m0_test.cpp
)
target_link_libraries(gc_engine_m0_test PRIVATE gc_engine)

add_executable(gc_engine_m1_test
    tests/unit/m1_test.cpp
)
target_link_libraries(gc_engine_m1_test PRIVATE gc_engine)

add_executable(gc_engine_m2_test
    tests/unit/m2_test.cpp
)
target_link_libraries(gc_engine_m2_test PRIVATE gc_engine)

add_executable(gc_engine_p4_test
    tests/unit/p4_test.cpp
)
target_link_libraries(gc_engine_p4_test PRIVATE gc_engine)

add_executable(gc_engine_tp_test
    tests/unit/tp_test.cpp
)
target_link_libraries(gc_engine_tp_test PRIVATE gc_engine)

add_executable(gc_engine_m3_m4_test
    tests/unit/m3_m4_test.cpp
)
target_link_libraries(gc_engine_m3_m4_test PRIVATE gc_engine)
