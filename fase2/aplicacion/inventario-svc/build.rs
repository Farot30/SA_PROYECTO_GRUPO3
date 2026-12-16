fn main() -> Result<(), Box<dyn std::error::Error>> {
    println!("cargo:rerun-if-changed=../../contratos/proto/ticketera/v1/ticketera.proto");
    tonic_build::configure()
        .build_server(true)
        .build_client(false)
        .compile_protos(
            &["../../contratos/proto/ticketera/v1/ticketera.proto"],
            &["../../contratos/proto"],
        )?;
    Ok(())
}
